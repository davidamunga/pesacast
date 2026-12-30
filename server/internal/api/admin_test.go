package api

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/davidamunga/pesacast/server/internal/auth"
	"github.com/davidamunga/pesacast/server/internal/deliver"
	"github.com/davidamunga/pesacast/server/internal/logs"
	"github.com/davidamunga/pesacast/server/internal/store"
	"github.com/davidamunga/pesacast/server/internal/updates"
)

func TestMain(m *testing.M) {
	auth.Memory = 64 // package auth tests the real one
	m.Run()
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

const (
	email    = "jane@example.com"
	password = "correct horse battery"
)

type site struct {
	t        *testing.T
	store    *store.Store
	dir      string
	handler  http.Handler
	contract *contract
	now      time.Time
	log      bytes.Buffer
}

func newSite(t *testing.T) *site { return newSiteAt(t, "https://pay.example.co.ke") }

func newSiteAt(t *testing.T, address string) *site {
	t.Helper()
	s := &site{t: t, dir: t.TempDir(), contract: loadContract(t), now: time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)}
	var err error
	s.store, err = store.Open(t.Context(), store.Options{DataDir: s.dir, KeyFile: filepath.Join(s.dir, "secret.key")})
	must(t, err)
	t.Cleanup(func() { s.store.Close() })
	log := logs.New(&s.log, slog.LevelInfo)
	out := &deliver.Sender{Store: s.store, Log: log, AllowPrivate: true, Now: time.Now}
	s.handler, err = New(Options{Log: log, Deliver: out, In: in, Store: s.store, Pages: pages, PublicURL: address, Version: "1.2.3",
		Updates: &updates.Checker{Version: "1.2.3", Log: log, Now: func() time.Time { return s.now }, From: s.github(t)},
		Proxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}, Now: func() time.Time { return s.now }})
	must(t, err)
	return s
}

// browser keeps cookies as a real one does, from one network.
type browser struct {
	*site
	from    string
	cookies map[string]string
	change  func(*http.Request) // for hostile requests
	last    string              // the last answer, as it came
}

func (s *site) browser(from string) *browser {
	return &browser{site: s, from: from, cookies: map[string]string{}}
}

func (b *browser) send(method, path string, form any) (*http.Response, map[string]any) {
	b.t.Helper()
	var sent []byte
	if form != nil {
		sent, _ = json.Marshal(form)
	}
	r := httptest.NewRequest(method, path, bytes.NewReader(sent))
	r.RemoteAddr = "10.0.0.2:5000"
	r.Header.Set("X-Forwarded-For", b.from)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if form != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	for name, value := range b.cookies {
		r.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	if b.change != nil {
		b.change(r)
	}
	w := httptest.NewRecorder()
	b.handler.ServeHTTP(w, r)
	res := w.Result()
	if res.Header.Get("Cache-Control") != "no-store" && res.Header.Get("Content-Type") != "image/png" {
		b.t.Fatalf("%s %s may be cached", method, path)
	}
	for _, c := range res.Cookies() {
		if !strings.HasPrefix(c.Name, "__Host-") || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Domain != "" {
			b.t.Fatalf("a careless cookie: %v", c)
		}
		if b.cookies[c.Name] = c.Value; c.MaxAge < 0 {
			delete(b.cookies, c.Name)
		}
	}
	body := b.contract.check(b.t, r, sent, res)
	b.last = string(body)
	var answer map[string]any
	json.Unmarshal(body, &answer)
	return res, answer
}

func (b *browser) want(status int, code string, method, path string, form any) map[string]any {
	b.t.Helper()
	res, answer := b.send(method, path, form)
	if got, _ := answer["code"].(string); res.StatusCode != status || got != code {
		b.t.Fatalf("%s %s: %d %v, not %d %s", method, path, res.StatusCode, answer, status, code)
	}
	if (status == 429) != (res.Header.Get("Retry-After") != "") {
		b.t.Fatal("Retry-After is missing, or should not be there")
	}
	return answer
}

func (b *browser) state(want string) {
	b.t.Helper()
	if got := b.want(200, "", "GET", "/api/session", nil)["state"]; got != want {
		b.t.Fatalf("%v, not %s", got, want)
	}
}

type form map[string]string

func (b *browser) signIn(status int, code, email, password string) {
	b.t.Helper()
	b.want(status, code, "POST", "/api/session", form{"email": email, "password": password})
}

func (s *site) setupCode() string {
	s.t.Helper()
	code, err := s.store.NewSetupLink(s.t.Context(), s.now)
	must(s.t, err)
	return code
}

// ready is a site with an owner, and the browser they set it up in.
func ready(t *testing.T) (*site, *browser) {
	t.Helper()
	s := newSite(t)
	b := s.browser("203.0.113.1")
	b.want(200, "", "POST", "/api/setup", form{"code": s.setupCode(), "name": "Jane", "email": email, "password": password})
	return s, b
}

func TestSettingUp(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	b := s.browser("203.0.113.1")
	b.state("setup")
	b.want(401, "signed_out", "GET", "/api/businesses", nil)
	old := s.setupCode()
	code := s.setupCode()
	account := func(change form) form {
		f := form{"code": code, "name": "  Jane   Wanjiru ", "email": " Jane@Example.com ", "password": password}
		for k, v := range change {
			f[k] = v
		}
		return f
	}
	for _, wrong := range []string{"", "setup_nope", old} {
		b.want(410, "link_ended", "POST", "/api/setup/check", form{"code": wrong})
		b.want(410, "link_ended", "POST", "/api/setup", account(form{"code": wrong}))
	}
	b.want(204, "", "POST", "/api/setup/check", form{"code": code})
	for field, values := range map[string][]string{
		"name":     {"", "   ", strings.Repeat("x", 81)},
		"email":    {"", "jane", "@example.com", "jane@", "ja ne@example.com", "a@b@c", strings.Repeat("x", 250) + "@example.com"},
		"password": {"", "short", "elevenchars", "password1234", "123456789012", "aaaaaaaaaaaa", "jane@example.com", "Jane12345678"},
	} {
		for _, v := range values {
			if got := b.want(422, "invalid", "POST", "/api/setup", account(form{field: v}))["field"]; got != field {
				t.Fatalf("%q was blamed on %v", v, got)
			}
		}
	}
	b.state("setup")

	// None of the above used up the code.
	got := b.want(200, "", "POST", "/api/setup", account(nil))["person"].(map[string]any)
	if got["name"] != "Jane Wanjiru" || got["email"] != email || got["role"] != "owner" {
		t.Fatal(got)
	}
	b.state("signed_in")

	stranger := s.browser("203.0.113.9")
	stranger.state("signed_out")
	stranger.want(409, "already_set_up", "POST", "/api/setup/check", form{"code": code})
	stranger.want(409, "already_set_up", "POST", "/api/setup", account(form{"email": "eve@example.com"}))
	if _, err := s.store.NewSetupLink(t.Context(), s.now); err == nil {
		t.Fatal("made a setup link for a server that has an owner")
	}
}

func TestASetupLinkEnds(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	code := s.setupCode()
	s.now = s.now.Add(24*time.Hour - time.Second)
	s.browser("203.0.113.1").want(204, "", "POST", "/api/setup/check", form{"code": code})
	s.now = s.now.Add(time.Second)
	s.browser("203.0.113.1").want(410, "link_ended", "POST", "/api/setup/check", form{"code": code})
}

func TestSigningInAndOut(t *testing.T) {
	t.Parallel()
	s, _ := ready(t)
	b := s.browser("203.0.113.2")
	b.state("signed_out")
	// The same answer, whichever is wrong.
	b.signIn(401, "wrong_password", email, "wrong horse battery")
	b.signIn(401, "wrong_password", "eve@example.com", password)
	b.signIn(401, "wrong_password", email, "")
	b.signIn(401, "wrong_password", strings.Repeat("x", 300)+"@example.com", password)
	if len(b.cookies) != 0 {
		t.Fatal(b.cookies)
	}
	b.signIn(200, "", " JANE@example.com", password)
	b.state("signed_in")
	copied := b.cookies[sessionCookie]
	b.want(204, "", "DELETE", "/api/session", nil)
	b.state("signed_out")
	b.want(204, "", "DELETE", "/api/session", nil)

	b.cookies[sessionCookie] = copied
	b.want(401, "signed_out", "GET", "/api/businesses", nil)
	b.cookies[sessionCookie] = "ses_nope"
	b.want(401, "signed_out", "GET", "/api/businesses", nil)
}

func TestTheSamePasswordTypedOnAnotherDevice(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	b := s.browser("203.0.113.1")
	b.want(200, "", "POST", "/api/setup", form{"code": s.setupCode(), "name": "Zoë", "email": email, "password": "cafe\u0301 au lait noir"})
	b.signIn(200, "", email, "caf\u00e9 au lait noir")
}

func TestSessionsEnd(t *testing.T) {
	t.Parallel()
	const day = 24 * time.Hour
	s, b := ready(t)
	s.now = s.now.Add(30*day - time.Second)
	b.state("signed_in") // and so it goes on
	s.now = s.now.Add(30 * day)
	b.state("signed_out")

	b.signIn(200, "", email, password)
	for range 4 {
		b.state("signed_in")
		s.now = s.now.Add(22 * day)
	}
	b.state("signed_in")
	s.now = s.now.Add(2 * day)
	b.state("signed_out") // 90 days in all, however much it is used
}

func TestResettingAPassword(t *testing.T) {
	t.Parallel()
	const fresh = "another long password"
	s, old := ready(t)
	owners, err := s.store.Owners(t.Context())
	must(t, err)
	replaced, err := s.store.NewResetLink(t.Context(), owners[0].ID, s.now)
	must(t, err)
	code, err := s.store.NewResetLink(t.Context(), owners[0].ID, s.now)
	must(t, err)

	b := s.browser("203.0.113.3")
	b.want(410, "link_ended", "POST", "/api/reset/check", form{"code": replaced})
	if got := b.want(200, "", "POST", "/api/reset/check", form{"code": code}); got["email"] != email {
		t.Fatal(got)
	}
	b.want(422, "invalid", "POST", "/api/reset", form{"code": code, "password": "short"})
	old.state("signed_in")
	b.want(200, "", "POST", "/api/reset", form{"code": code, "password": fresh})
	b.state("signed_in")
	old.state("signed_out")
	b.want(410, "link_ended", "POST", "/api/reset", form{"code": code, "password": fresh})

	b.signIn(401, "wrong_password", email, password)
	b.signIn(200, "", email, fresh)

	// A code works only for what it was made for.
	other := newSite(t)
	other.browser("203.0.113.3").want(410, "link_ended", "POST", "/api/reset", form{"code": other.setupCode(), "password": fresh})
}

func TestGuessingIsSlowedButTheOwnerIsNotShutOut(t *testing.T) {
	t.Parallel()
	s, known := ready(t)
	// A stranger tries from many networks. Nobody has the second email, and that must not show.
	for _, target := range []string{email, "nobody@example.com"} {
		for i := range 10 {
			s.browser(netip.AddrFrom4([4]byte{198, 51, 100, byte(i)}).String()).signIn(401, "wrong_password", target, "wrong horse battery")
		}
		s.browser("198.51.100.77").signIn(429, "slow_down", target, "wrong horse battery")
	}
	// Even the right password has to wait, or the answer would tell which one is right.
	s.browser("198.51.100.78").signIn(429, "slow_down", email, password)
	// The owner's own browser does not.
	known.want(204, "", "DELETE", "/api/session", nil)
	known.signIn(200, "", email, password)

	s.now = s.now.Add(time.Minute)
	s.browser("198.51.100.79").signIn(401, "wrong_password", email, "wrong horse battery")
	s.browser("198.51.100.79").signIn(429, "slow_down", email, "wrong horse battery")

	// A mark that is made up is worth nothing, and a stolen one is no way around it.
	thief := s.browser("198.51.100.80")
	thief.cookies[browserCookie] = "v1:nope"
	thief.signIn(429, "slow_down", email, password)
	thief.cookies[browserCookie] = known.cookies[browserCookie]
	for range 10 {
		thief.signIn(401, "wrong_password", email, "wrong horse battery")
	}
	thief.signIn(429, "slow_down", email, password)
}

func TestOneNetworkIsSlowed(t *testing.T) {
	t.Parallel()
	s, _ := ready(t)
	b := s.browser("198.51.100.1")
	for i := range 20 {
		b.signIn(401, "wrong_password", string(rune('a'+i))+"@example.com", password)
	}
	b.signIn(429, "slow_down", "z@example.com", password)
	b.want(429, "slow_down", "POST", "/api/reset/check", form{"code": "x"})
	b.want(429, "slow_down", "POST", "/api/setup/check", form{"code": "x"})
	s.browser("198.51.100.2").signIn(200, "", email, password)

	// Signing in to your own account between guesses must not give new tries.
	c := s.browser("198.51.100.3")
	for i := range 20 {
		if i%5 == 0 {
			delete(c.cookies, browserCookie)
			c.signIn(200, "", email, password)
		}
		c.signIn(401, "wrong_password", string(rune('a'+i))+"@example.org", password)
	}
	c.signIn(429, "slow_down", "z@example.org", password)
}

func TestOtherWebsitesCannotUseASession(t *testing.T) {
	t.Parallel()
	_, b := ready(t)
	post := func(status int, code string) {
		t.Helper()
		b.want(status, code, "POST", "/api/businesses", form{"name": "Shop"})
	}
	b.change = func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }
	post(403, "other_site")
	b.want(403, "other_site", "DELETE", "/api/session", nil)
	b.change = func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-site") } // another name on the same domain
	post(403, "other_site")
	b.change = func(r *http.Request) { // an old browser
		r.Header.Del("Sec-Fetch-Site")
		r.Header.Set("Origin", "https://evil.example")
	}
	post(403, "other_site")
	b.change = func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }
	post(400, "bad_request")
	b.change = func(r *http.Request) { // a proxy that changes the Host header
		r.Header.Del("Sec-Fetch-Site")
		r.Header.Set("Origin", "https://pay.example.co.ke")
		r.Host = "server:8080"
	}
	post(200, "")
}

func TestBusinesses(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	b.send("GET", "/api/businesses", nil) // an empty list, not null
	b.want(422, "invalid", "POST", "/api/businesses", form{"name": " "})
	b.want(200, "", "POST", "/api/businesses", form{"name": " Mama  Njeri Stores"})
	all, err := s.store.Businesses(t.Context())
	if err != nil || len(all) != 1 || all[0].Name != "Mama Njeri Stores" {
		t.Fatal(all, err)
	}

	// There are no other roles yet, but one must not get in by accident when there are.
	db, err := sql.Open("sqlite", filepath.Join(s.dir, "pesacast.db"))
	must(t, err)
	defer db.Close()
	_, err = db.Exec(`UPDATE people SET role = 'viewer'`)
	must(t, err)
	b.want(403, "not_allowed", "GET", "/api/businesses", nil)
	b.want(403, "not_allowed", "POST", "/api/businesses", form{"name": "Shop"})
}

func TestEveryRouteButTheseNeedsAnOwner(t *testing.T) {
	t.Parallel()
	open := "GET /api/session POST /api/session DELETE /api/session POST /api/setup/check POST /api/setup POST /api/reset/check POST /api/reset"
	s, b := ready(t)
	for route := range (&admin{}).routes() {
		if method, path, _ := strings.Cut(route, " "); !strings.Contains(open, route) {
			s.browser("203.0.113.5").want(401, "signed_out", method, path, form{"name": "x"})
		}
	}

	// Anyone who is signed in can manage their own account, and nothing else.
	db, err := sql.Open("sqlite", filepath.Join(s.dir, "pesacast.db"))
	must(t, err)
	defer db.Close()
	_, err = db.Exec(`UPDATE people SET role = 'viewer'`)
	must(t, err)
	for route := range (&admin{}).routes() {
		if method, path, _ := strings.Cut(route, " "); !strings.Contains(open, route) && !strings.HasPrefix(path, "/api/account") {
			b.want(403, "not_allowed", method, path, form{"name": "x"})
		}
	}
	b.want(200, "", "GET", "/api/account/devices", nil)
}

func TestBrokenRequests(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	for _, body := range []string{"", "{", "[]", `"x"`, `{"email": 1}`, `{"email": "` + strings.Repeat("x", maxForm) + `"}`} {
		b.change = func(r *http.Request) {
			r.Body = http.NoBody
			if body != "" {
				r.Body = httptest.NewRequest("POST", "/", strings.NewReader(body)).Body
			}
		}
		b.want(400, "bad_request", "POST", "/api/session", form{})
	}
	b.change = nil
	b.want(404, "not_found", "GET", "/api/nothing", nil)
	b.want(404, "not_found", "PUT", "/api/session", nil)

	s.store.Close()
	b.want(503, "failed", "GET", "/api/session", nil)
	b.want(503, "failed", "POST", "/api/session", form{"email": email, "password": password})
}

func TestTheAdminLogsNothingPrivate(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	b.signIn(401, "wrong_password", email, "s3cret horse battery")
	b.signIn(401, "wrong_password", "s3cret@example.com", password)
	b.want(410, "link_ended", "POST", "/api/reset", form{"code": "s3cret", "password": "s3cret horse battery"})
	b.want(404, "not_found", "GET", "/api/s3cret", nil)
	b.signIn(200, "", email, password)
	got := s.log.String()
	for _, private := range []string{"s3cret", "Jane", "jane", password, b.cookies[sessionCookie], "203.0.113"} {
		if strings.Contains(got, private) {
			t.Fatalf("%q is in the log:\n%s", private, got)
		}
	}
	for _, want := range []string{`msg="signed in"`, `msg="the server was set up"`, `msg="a sign-in was refused"`, `route="POST /api/session"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("%s is not in the log:\n%s", want, got)
		}
	}
}

func TestWhereARequestComesFrom(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	v := &visitors{log: logs.New(&log, slog.LevelInfo), proxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("10.0.0.0/8")}}
	for _, c := range []struct {
		remote    string
		forwarded []string
		want      string
		sure      bool
	}{
		{"203.0.113.1:99", nil, "203.0.113.1", true},
		{"[::ffff:203.0.113.1]:99", nil, "203.0.113.1", true},
		{"[2001:db8:1:2:3:4:5:6]:99", nil, "2001:db8:1:2::/64", true},
		{"10.0.0.2:99", []string{"203.0.113.1"}, "203.0.113.1", true},
		{"10.0.0.2:99", []string{"203.0.113.1, 10.0.0.9"}, "203.0.113.1", true},
		{"10.0.0.2:99", []string{"203.0.113.1", "10.0.0.9"}, "203.0.113.1", true},
		{"10.0.0.2:99", []string{"6.6.6.6, 203.0.113.1"}, "203.0.113.1", true}, // the first was made up by the visitor
		{"10.0.0.2:99", nil, "10.0.0.2", false},
		{"10.0.0.2:99", []string{"10.0.0.1"}, "10.0.0.1", false}, // Docker hides some visitors like this
		{"10.0.0.2:99", []string{"203.0.113.1, rubbish"}, "10.0.0.2", false},
		{"203.0.113.1:99", []string{"6.6.6.6"}, "203.0.113.1", false}, // a proxy we were not told of, or a liar
		{"@", nil, "unknown", false},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		r.Header["X-Forwarded-For"] = c.forwarded
		if got, sure := v.address(r); got != c.want || sure != c.sure {
			t.Errorf("%+v: %s %v", c, got, sure)
		}
	}
	if strings.Count(log.String(), "PESACAST_TRUSTED_PROXIES") != 1 || strings.Contains(log.String(), "203.0") {
		t.Error(log.String())
	}
}
