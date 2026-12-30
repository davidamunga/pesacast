package api

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/davidamunga/pesacast/server/internal/store"
)

type fields map[string]any

func (f fields) with(name string, value any) fields {
	out := fields{name: value}
	for k, v := range f {
		if k != name {
			out[k] = v
		}
	}
	return out
}

func everyNumber() fields {
	return fields{"name": "Online shop", "every_number": true, "money_out": false, "balances": false, "current": password}
}

func TestManagingKeys(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	h, other := s.till("Mama Njeri Stores"), s.till("Baraka Hardware")
	keys := func() []any { return b.want(200, "", "GET", h.path("/integrations"), nil)["keys"].([]any) }

	b.want(422, "invalid", "POST", h.path("/keys"), everyNumber().with("name", " "))
	b.want(422, "invalid", "POST", h.path("/keys"), everyNumber().with("current", "wrong"))
	b.want(422, "invalid", "POST", h.path("/keys"), everyNumber().with("every_number", false))
	b.want(422, "invalid", "POST", h.path("/keys"), everyNumber().with("every_number", false).with("numbers", []string{other.number.ID}))
	if len(keys()) != 0 {
		t.Fatal("one was made")
	}
	b.want(422, "invalid", "POST", h.path("/keys"), everyNumber().with("account", "bank"))
	made := b.want(200, "", "POST", h.path("/keys"), everyNumber().with("account", "till").with("every_number", false).with("numbers", []string{h.number.ID}))
	token, id := made["token"].(string), made["id"].(string)
	k := keys()[0].(map[string]any)
	if !strings.HasPrefix(token, "pck_") || !strings.HasSuffix(token, k["end"].(string)) || k["used_at"] != nil || k["numbers"].([]any)[0] != h.number.ID {
		t.Fatal(k)
	}
	if strings.Contains(b.last, token) || strings.Contains(s.log.String(), token) {
		t.Fatal("the key is shown again")
	}
	b.want(404, "not_found", "DELETE", other.path("/keys/"+id), nil)
	b.want(204, "", "DELETE", h.path("/keys/"+id), nil)
	b.want(404, "not_found", "DELETE", h.path("/keys/"+id), nil)
}

func TestManagingWebhooks(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	h, other := s.till("Mama Njeri Stores"), s.till("Baraka Hardware")
	var status atomic.Int32
	status.Store(404)
	shop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.WriteHeader(int(status.Load()))
	}))
	defer shop.Close()

	form1 := everyNumber().with("url", shop.URL)
	for _, wrong := range []string{"", "shop.example", "ftp://shop.example", "http://169.254.169.254/x"} {
		if got := b.want(422, "invalid", "POST", h.path("/webhooks"), form1.with("url", wrong)); got["field"] != "url" {
			t.Fatal(got)
		}
	}
	b.want(422, "invalid", "POST", h.path("/webhooks"), form1.with("current", "wrong"))
	made := b.want(200, "", "POST", h.path("/webhooks"), form1)
	at := h.path("/webhooks/" + made["id"].(string))
	h.receive(as("EXP1"))
	w := b.want(200, "", "GET", at, nil)
	if w["paused"] != "new" || w["waiting"] != 1.0 || strings.Contains(b.last, made["secret"].(string)) {
		t.Fatal(w)
	}

	if got := b.want(200, "", "POST", at+"/start", nil); got["started"] != false || got["problem"] != "answer" || got["status"] != 404.0 {
		t.Fatal(got)
	}
	if b.want(200, "", "GET", at, nil)["paused"] != "new" {
		t.Fatal("it started without passing the test")
	}
	status.Store(200)
	if got := b.want(200, "", "POST", at+"/start", nil); got["started"] != true {
		t.Fatal(got)
	}
	if w := b.want(200, "", "GET", at, nil); w["paused"] != nil {
		t.Fatal(w)
	}
	b.want(204, "", "POST", at+"/pause", nil)
	if w := b.want(200, "", "GET", at, nil); w["paused"] != "person" {
		t.Fatal(w)
	}

	found := b.list(at + "/deliveries")
	if len(found) != 1 || found[0]["state"] != "waiting" {
		t.Fatal(found)
	}
	if len(b.list(at+"/deliveries?show=failed")) != 0 {
		t.Fatal("it did not fail")
	}
	b.want(204, "", "POST", at+"/send-again", form{})
	b.want(204, "", "POST", at+"/send-again", form{"payment": found[0]["payment"].(map[string]any)["id"].(string)})
	b.want(404, "not_found", "POST", at+"/send-again", form{"payment": "pay_none"})

	b.want(422, "invalid", "PATCH", at, form1.with("current", "wrong"))
	b.want(204, "", "PATCH", at, form1.with("name", "Books").with("url", shop.URL+"/new"))
	if w := b.want(200, "", "GET", at, nil); w["paused"] != "new" || w["name"] != "Books" {
		t.Fatal(w)
	}
	b.want(422, "invalid", "POST", at+"/secret", form{"current": "wrong"})
	if got := b.want(200, "", "POST", at+"/secret", form{"current": password}); got["secret"] == made["secret"] {
		t.Fatal("the same secret")
	}

	theirs := other.path("/webhooks/" + made["id"].(string))
	b.want(404, "not_found", "GET", theirs, nil)
	b.want(404, "not_found", "DELETE", theirs, nil)
	b.want(404, "not_found", "POST", theirs+"/start", nil)
	b.want(404, "not_found", "GET", theirs+"/deliveries", nil)

	var last *http.Response
	for range 11 {
		last, _ = b.send("POST", at+"/start", nil)
	}
	if last.StatusCode != 429 {
		t.Fatal("tests are not limited", last.StatusCode)
	}
	b.want(204, "", "DELETE", at, nil)
	b.want(404, "not_found", "GET", at, nil)
	if strings.Contains(s.log.String(), shop.URL) || strings.Contains(s.log.String(), made["secret"].(string)) {
		t.Fatal("the log holds the address or secret")
	}
}

func (s *site) script(token string) *browser {
	b := s.browser("203.0.113.77")
	b.change = func(r *http.Request) {
		r.Header.Del("Sec-Fetch-Site")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
	}
	return b
}

func (h till) key(a store.Access) *browser {
	h.t.Helper()
	_, token, err := h.store.AddKey(h.t.Context(), h.business, "Books", a)
	must(h.t, err)
	return h.script(token)
}

func refsOf(page map[string]any) string {
	var all []string
	for _, p := range page["payments"].([]any) {
		all = append(all, p.(map[string]any)["ref"].(string))
	}
	return strings.Join(all, " ")
}

func TestThePublicAPI(t *testing.T) {
	t.Parallel()
	s, _ := ready(t)
	h, other := s.till("Mama Njeri Stores"), s.till("Baraka Hardware")
	other.receive(as("THEIRS"))
	balance := int64(100)
	h.receive(as("A1"), func(p *store.Payment) { p.Ref, p.Direction, p.Balance = "A2", "sent", &balance },
		func(p *store.Payment) { p.Ref, p.Time, p.Amount = "A3", p.Time.Add(-24*time.Hour), 120050 })
	full := h.key(store.Access{EveryNumber: true, MoneyOut: true, Balances: true})
	get := func(query, want string) map[string]any {
		t.Helper()
		page := full.want(200, "", "GET", "/v1/payments"+query, nil)
		if got := refsOf(page); got != want {
			t.Fatalf("%s: %q, not %q", query, got, want)
		}
		return page
	}
	get("", "A3 A2 A1")
	page := get("?limit=2", "A3 A2")
	if page["more"] != true {
		t.Fatal(page)
	}
	get(fmt.Sprint("?limit=2&before=", page["next"]), "A1")
	page = get("?after=0&limit=2", "A1 A2")
	page = get(fmt.Sprint("?after=", page["next"]), "A3")
	// Asking again and again, with nothing new, must not lose the place.
	if again := get(fmt.Sprint("?after=", page["next"]), ""); again["next"] != page["next"] || again["more"] != false {
		t.Fatal(again)
	}
	full.want(409, "after_too_high", "GET", fmt.Sprint("/v1/payments?after=", page["next"].(float64)+1), nil)
	get("?ref=a2", "A2")
	get("?direction=received", "A3 A1")
	get("?number="+h.number.ID, "A3 A2 A1")
	get("?account=mpesa", "A3 A2 A1")
	get("?account=till", "")
	get("?number="+other.number.ID, "")
	get("?from=2026-12-29", "A2 A1")
	get("?to=2026-12-29", "A3")
	get("?from=2026-12-29T12:00:00+03:00", "A2 A1")
	get("?from=2026-12-29T09:00:01Z", "")
	for _, wrong := range []string{"?after=1&before=2", "?after=x", "?before=0", "?limit=0", "?limit=101", "?refs=A1", "?ref=", "?ref=a&ref=b", "?from=today", "?%zz"} {
		full.want(400, "bad_request", "GET", "/v1/payments"+wrong, nil)
	}

	one := get("?ref=A3", "A3")["payments"].([]any)[0].(map[string]any)
	if !strings.Contains(full.last, `"amount":1200.50`) || one["time"] != "2026-12-28T12:00:00+03:00" || one["number"].(map[string]any)["phone"] != "0712345678" {
		t.Fatal(full.last)
	}
	if full.want(200, "", "GET", "/v1/payments/"+one["id"].(string), nil)["ref"] != "A3" {
		t.Fatal("not the same")
	}
	if n := full.want(200, "", "GET", "/v1/numbers", nil)["numbers"].([]any); len(n) != 1 {
		t.Fatal(n)
	}

	less := h.key(store.Access{EveryNumber: true})
	if got := refsOf(less.want(200, "", "GET", "/v1/payments", nil)); got != "A3 A1" {
		t.Fatal(got)
	}
	hidden := get("?ref=A2", "A2")["payments"].([]any)[0].(map[string]any)
	if hidden["balance"] != 1.0 {
		t.Fatal(hidden)
	}
	less.want(404, "not_found", "GET", "/v1/payments/"+hidden["id"].(string), nil)
	none := h.key(store.Access{Numbers: []string{}})
	if got := refsOf(none.want(200, "", "GET", "/v1/payments", nil)); got != "" || len(none.want(200, "", "GET", "/v1/numbers", nil)["numbers"].([]any)) != 0 {
		t.Fatal(got)
	}

	full.want(404, "not_found", "GET", "/v1/nothing", nil)
	full.want(404, "not_found", "POST", "/v1/payments", form{})
	if res, _ := full.send("GET", "/v1/payments", nil); res.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("web pages can read it")
	}
	full.want(401, "signed_out", "GET", "/api/businesses", nil)
}

func TestKeysAreCheckedAndLimited(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	h := s.till("Mama Njeri Stores")
	b.want(401, "no_key", "GET", "/v1/payments", nil) // a session is not a key
	good := h.key(store.Access{EveryNumber: true})
	for range 25 {
		good.want(200, "", "GET", "/v1/numbers", nil)
	}
	s.now = s.now.Add(time.Minute)
	for range 120 {
		good.want(200, "", "GET", "/v1/numbers", nil)
	}
	good.want(429, "slow_down", "GET", "/v1/numbers", nil)
	h.key(store.Access{EveryNumber: true}).want(200, "", "GET", "/v1/numbers", nil) // another key is not held up
	s.now = s.now.Add(time.Second)
	good.want(200, "", "GET", "/v1/numbers", nil)

	bad := s.script("pck_wrong")
	for range 20 {
		bad.want(401, "no_key", "GET", "/v1/payments", nil)
	}
	bad.want(429, "slow_down", "GET", "/v1/payments", nil)
	s.browser("198.51.100.1").want(401, "no_key", "GET", "/v1/payments", nil)
}
