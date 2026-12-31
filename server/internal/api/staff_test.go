package api

import (
	"bufio"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/davidamunga/pesacast/server/internal/logs"
	"github.com/davidamunga/pesacast/server/internal/store"
)

func sees(b store.BusinessID, numbers ...string) []fields {
	return []fields{{"id": b, "every_number": len(numbers) == 0, "numbers": append([]string{}, numbers...)}}
}

func gets(role string, businesses []fields) fields {
	return fields{"role": role, "businesses": businesses, "current": password}
}

func codeIn(link map[string]any) string {
	_, code, _ := strings.Cut(link["path"].(string), "#")
	return code
}

// joins invites someone, who then makes an account.
func (b *browser) joins(name, role string, businesses []fields) (*browser, string) {
	b.t.Helper()
	made := b.want(200, "", "POST", "/api/invites", gets(role, businesses).with("name", name))
	them := b.browser("203.0.113.60")
	who := them.want(200, "", "POST", "/api/join", form{"code": codeIn(made), "name": name, "email": name + "@example.com", "password": password})
	return them, who["person"].(map[string]any)["id"].(string)
}

func (b *browser) people() (people, invites []any) {
	b.t.Helper()
	all := b.want(200, "", "GET", "/api/people", nil)
	return all["people"].([]any), all["invites"].([]any)
}

func TestInviting(t *testing.T) {
	t.Parallel()
	s, owner := ready(t)
	h := s.till("Shop")
	form1 := gets("viewer", sees(h.business, h.number.ID)).with("name", " Grace  W ")
	for field, wrong := range map[string]fields{
		"name":       form1.with("name", " "),
		"role":       form1.with("role", "boss"),
		"businesses": form1.with("businesses", []fields{}),
		"numbers":    form1.with("businesses", []fields{{"id": h.business, "every_number": false}}),
		"current":    form1.with("current", "not this one"),
	} {
		if got := owner.want(422, "invalid", "POST", "/api/invites", wrong)["field"]; got != field {
			t.Errorf("%s was blamed on %v", field, got)
		}
	}
	owner.want(404, "not_found", "POST", "/api/invites", form1.with("businesses", sees("biz_none")))
	owner.want(404, "not_found", "POST", "/api/invites", form1.with("businesses", sees(h.business, "num_none")))
	if _, invites := owner.people(); len(invites) != 0 {
		t.Fatal(invites)
	}

	made := owner.want(200, "", "POST", "/api/invites", form1)
	code := codeIn(made)
	if made["address"] != "https://pay.example.co.ke" || !strings.HasPrefix(made["path"].(string), "/join#join_") || made["ends_at"] != "2026-12-30T09:00:00Z" {
		t.Fatal(made)
	}
	if _, invites := owner.people(); len(invites) != 1 || invites[0].(map[string]any)["name"] != "Grace W" || strings.Contains(owner.last, code) {
		t.Fatal(owner.last)
	}
	b := s.browser("203.0.113.7")
	b.want(410, "link_ended", "POST", "/api/join/check", form{"code": "join_nope"})
	if got := b.want(200, "", "POST", "/api/join/check", form{"code": code}); got["name"] != "Grace W" || got["role"] != "viewer" || got["businesses"].([]any)[0] != "Shop" {
		t.Fatal(got)
	}
	account := fields{"code": code, "name": "Grace Wairimu", "email": "Grace@example.com", "password": password}
	for field, v := range map[string]string{"name": "", "email": "x", "password": "short"} {
		if got := b.want(422, "invalid", "POST", "/api/join", account.with(field, v))["field"]; got != field {
			t.Error(got, field)
		}
	}
	// Someone has this email. That does not use up the link.
	b.want(422, "invalid", "POST", "/api/join", account.with("email", email))
	who := b.want(200, "", "POST", "/api/join", account)["person"].(map[string]any)
	if who["name"] != "Grace Wairimu" || who["email"] != "grace@example.com" || who["role"] != "viewer" {
		t.Fatal(who)
	}
	b.state("signed_in")
	b.want(200, "", "GET", h.path("/payments"), nil)
	b.want(403, "not_allowed", "GET", h.path("/totals"), nil)
	b.want(410, "link_ended", "POST", "/api/join", account.with("email", "other@example.com"))
	if people, invites := owner.people(); len(people) != 2 || len(invites) != 0 {
		t.Fatal(people, invites)
	}

	// A link ends after a day, or when an owner ends it.
	code = codeIn(owner.want(200, "", "POST", "/api/invites", form1))
	_, invites := owner.people()
	owner.want(204, "", "DELETE", "/api/invites/"+invites[0].(map[string]any)["id"].(string), nil)
	b.want(410, "link_ended", "POST", "/api/join/check", form{"code": code})
	code = codeIn(owner.want(200, "", "POST", "/api/invites", form1))
	s.now = s.now.Add(24 * time.Hour)
	b.want(410, "link_ended", "POST", "/api/join/check", form{"code": code})
	if _, invites := owner.people(); len(invites) != 0 {
		t.Fatal(invites)
	}
}

func TestManagingStaff(t *testing.T) {
	t.Parallel()
	s, owner := ready(t)
	h := s.till("Shop")
	b, id := owner.joins("sam", "viewer", sees(h.business, h.number.ID))
	at := "/api/people/" + id
	b.want(403, "not_allowed", "GET", h.path("/totals"), nil)
	owner.want(422, "invalid", "PATCH", at, gets("manager", sees(h.business)).with("current", "not this one"))
	owner.want(204, "", "PATCH", at, gets("manager", sees(h.business)))
	b.want(200, "", "GET", h.path("/totals"), nil)

	// Who connects a phone sees its token, so an owner can see who did.
	added := b.want(200, "", "POST", h.path("/numbers"), form{"name": "Till B", "phone": "0712"})["number"]
	connected := func() []any {
		t.Helper()
		people, _ := owner.people()
		for _, p := range people {
			if p := p.(map[string]any); p["id"] == id {
				return p["phones"].([]any)
			}
		}
		t.Fatal("they are not there")
		return nil
	}
	phones := connected()
	if len(phones) != 1 || phones[0].(map[string]any)["id"] != added || phones[0].(map[string]any)["name"] != "Till B" {
		t.Fatal(phones)
	}
	owner.want(200, "", "POST", h.path("/numbers/"+added.(string)+"/replace"), nil)
	if phones = connected(); len(phones) != 0 {
		t.Fatal("it was connected again by someone else", phones)
	}

	// A reset link signs them out only once it is used.
	owner.want(422, "invalid", "POST", at+"/reset", form{"current": "not this one"})
	link := owner.want(200, "", "POST", at+"/reset", form{"current": password})
	b.state("signed_in")
	if !strings.HasPrefix(link["path"].(string), "/reset#reset_") {
		t.Fatal(link)
	}
	b.want(200, "", "POST", "/api/reset", form{"code": codeIn(link), "password": password + " 2"})
	owner.want(204, "", "DELETE", at+"/devices", nil)
	b.state("signed_out")
	b.signIn(200, "", "sam@example.com", password+" 2")

	// Whoever connected a phone still knows its token after they are removed.
	again := func() []any {
		t.Helper()
		return owner.want(200, "", "GET", "/api/people", nil)["connect_again"].([]any)
	}
	b.want(200, "", "POST", h.path("/numbers/"+added.(string)+"/replace"), nil)
	gone := b.want(200, "", "POST", h.path("/numbers"), form{"name": "Till C", "phone": "0713"})["number"].(string)
	if all := again(); len(all) != 0 {
		t.Fatal("they are still here", all)
	}

	owner.want(204, "", "DELETE", at, nil)
	if all := again(); len(all) != 2 || all[0].(map[string]any)["id"] != added || all[0].(map[string]any)["business"] != string(h.business) || all[1].(map[string]any)["id"] != gone {
		t.Fatal(all)
	}
	owner.want(204, "", "DELETE", h.path("/numbers/"+gone), nil)
	owner.want(200, "", "POST", h.path("/numbers/"+added.(string)+"/replace"), nil)
	if all := again(); len(all) != 0 {
		t.Fatal("connected again, or removed", all)
	}
	b.state("signed_out")
	b.signIn(401, "wrong_password", "sam@example.com", password+" 2")
	for method, path := range map[string]string{"DELETE": at, "PATCH": at} {
		var body any
		if method == "PATCH" {
			body = gets("owner", nil).with("businesses", []fields{})
		}
		owner.want(404, "not_found", method, path, body)
	}
}

func TestSigningInOnASharedDevice(t *testing.T) {
	t.Parallel()
	s, _ := ready(t)
	// The cookie stays for the longest that an owner can choose. The server ends the sign-in.
	for shared, seconds := range map[bool]int{true: 24 * 60 * 60, false: 90 * 24 * 60 * 60} {
		b := s.browser("203.0.113.8")
		res, answer := b.send("POST", "/api/session", fields{"email": email, "password": password, "shared": shared})
		var last *http.Cookie
		for _, c := range res.Cookies() {
			if c.Name == sessionCookie {
				last = c
			}
		}
		if last == nil || last.MaxAge != seconds {
			t.Fatal(shared, answer, last)
		}
		start := s.now
		s.now = start.Add(12*time.Hour - time.Second)
		b.state("signed_in")
		s.now = start.Add(12 * time.Hour)
		b.state(map[bool]string{true: "signed_out", false: "signed_in"}[shared])
		s.now = start
	}
}

func TestThereIsAlwaysAnOwner(t *testing.T) {
	t.Parallel()
	s, owner := ready(t)
	h := s.till("Shop")
	people, _ := owner.people()
	me := "/api/people/" + people[0].(map[string]any)["id"].(string)
	owner.want(409, "last_owner", "DELETE", me, nil)
	owner.want(409, "last_owner", "PATCH", me, gets("viewer", sees(h.business)))
	owner.state("signed_in")
	second, id := owner.joins("eve", "owner", []fields{})
	owner.want(204, "", "PATCH", "/api/people/"+id, gets("viewer", sees(h.business)))
	second.want(403, "not_allowed", "GET", "/api/people", nil)
	owner.want(204, "", "PATCH", "/api/people/"+id, gets("owner", []fields{}))
	second.want(204, "", "DELETE", me, nil)
	owner.state("signed_out")
}

// An open page must not wait for its next beat, which is 25 seconds away.
func TestAnOpenPageClosesWhenAccessEnds(t *testing.T) {
	t.Parallel()
	s, owner := ready(t)
	h := s.till("Shop")
	handler, err := New(Options{Log: logs.New(io.Discard, slog.LevelInfo), In: in, Store: s.store, Pages: pages, Now: func() time.Time { return s.now }})
	must(t, err)
	server := httptest.NewServer(handler)
	defer server.Close()
	other := s.till("Other")
	for name, end := range map[string]func(at string){
		"removed":   func(at string) { owner.want(204, "", "DELETE", at, nil) },
		"signedout": func(at string) { owner.want(204, "", "DELETE", at+"/devices", nil) },
		"moved":     func(at string) { owner.want(204, "", "PATCH", at, gets("viewer", sees(other.business))) },
		"signsthem": func(string) {},
	} {
		b, id := owner.joins(name, "viewer", sees(h.business))
		r, err := http.NewRequestWithContext(t.Context(), "GET", server.URL+h.path("/live"), nil)
		must(t, err)
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: b.cookies[sessionCookie]})
		res, err := http.DefaultClient.Do(r)
		must(t, err)
		lines := bufio.NewScanner(res.Body)
		if !lines.Scan() || lines.Text() != "retry: 2000" {
			t.Fatal(name, lines.Text())
		}
		start := time.Now()
		if end("/api/people/" + id); name == "signsthem" {
			b.want(204, "", "DELETE", "/api/session", nil)
		}
		for lines.Scan() {
			if lines.Text() != "" {
				t.Fatal(name, "was told", lines.Text())
			}
		}
		if waited := time.Since(start); waited > 10*time.Second {
			t.Fatal(name, "took", waited)
		}
		res.Body.Close()
	}
}
