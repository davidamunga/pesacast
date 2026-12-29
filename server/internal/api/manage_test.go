package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func (b *browser) list(path string) (all []map[string]any) {
	b.t.Helper()
	if res, body := b.raw(path); res.StatusCode != 200 || json.Unmarshal([]byte(body), &all) != nil {
		b.t.Fatal(res.StatusCode, body)
	}
	return all
}

func TestManagingNumbers(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	h, other := s.till("Mama Njeri Stores"), s.till("Baraka Hardware")
	for _, wrong := range []form{{"name": " ", "phone": "0712"}, {"name": "Till", "phone": "none"}, {"name": "Till", "phone": strings.Repeat("1", 31)}} {
		b.want(422, "invalid", "POST", h.path("/numbers"), wrong)
	}
	made := b.want(200, "", "POST", h.path("/numbers"), form{"name": " Moi  Avenue ", "phone": "0712 345 678"})
	id := made["number"].(string)
	if made["address"] != "https://pay.example.co.ke" || made["path"] != "/in/"+id || !strings.HasPrefix(made["token"].(string), "pct_") || !strings.HasPrefix(made["secret"].(string), "pcs_") {
		t.Fatal("not what the phone needs")
	}
	if n := b.want(200, "", "GET", h.path("/numbers/"+id), nil); n["name"] != "Moi Avenue" || n["waiting"] != true || n["latest"] != nil {
		t.Fatal(n)
	}
	known, err := s.store.Credentials(t.Context(), id)
	if err != nil || len(known) != 1 || !known[0].HasToken(made["token"].(string)) || known[0].Secret != made["secret"] {
		t.Fatal("the phone could not connect with this", err)
	}

	h.receive(as("EXP1"))
	if n := b.want(200, "", "GET", h.path("/numbers/"+h.number.ID), nil); n["latest"].(map[string]any)["ref"] != "EXP1" || n["waiting"] != false {
		t.Fatal(n)
	}
	again := b.want(200, "", "POST", h.path("/numbers/"+h.number.ID+"/replace"), nil)
	if again["token"] == made["token"] || b.want(200, "", "GET", h.path("/numbers/"+h.number.ID), nil)["waiting"] != true {
		t.Fatal("no new token")
	}
	h.receive(as("EXP2")) // the old phone still works

	b.want(204, "", "PATCH", h.path("/numbers/"+id), form{"name": "Kimathi", "phone": "555"})
	b.want(204, "", "DELETE", h.path("/numbers/"+id), nil)
	b.want(404, "not_found", "GET", h.path("/numbers/"+id), nil)
	for _, theirs := range []string{h.path("/numbers/" + other.number.ID), h.path("/numbers/" + id)} {
		b.want(404, "not_found", "GET", theirs, nil)
		b.want(404, "not_found", "PATCH", theirs, form{"name": "x", "phone": "1"})
		b.want(404, "not_found", "DELETE", theirs, nil)
		b.want(404, "not_found", "POST", theirs+"/replace", nil)
	}

	b.want(204, "", "PATCH", h.path(""), form{"name": "Njeri & Sons"})
	b.want(422, "invalid", "PATCH", h.path(""), form{"name": ""})
	all := b.list("/api/businesses")
	if len(all) != 2 || all[0]["name"] != "Njeri & Sons" || all[0]["numbers"] != 1.0 || all[0]["received"] != 100_000.0 || all[1]["received"] != 0.0 {
		t.Fatal(all)
	}
	for _, private := range []string{made["token"].(string), made["secret"].(string), again["token"].(string), "Njeri", "Kimathi", "Moi", "0712"} {
		if strings.Contains(s.log.String(), private) {
			t.Fatal("something private is in the log")
		}
	}
}

func TestYourAccount(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	const next = "another long secret 77"
	phone := s.browser("203.0.113.9")
	phone.change = func(r *http.Request) {
		r.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1")
	}
	phone.signIn(200, "", email, password)
	devices := b.list("/api/account/devices")
	if len(devices) != 2 || devices[0]["this"] != true || devices[0]["name"] != "A browser" || devices[1]["name"] != "Safari on iPhone" {
		t.Fatal(devices)
	}
	b.want(204, "", "DELETE", "/api/account/devices/"+devices[1]["id"].(string), nil)
	phone.state("signed_out")
	phone.signIn(200, "", email, password)
	b.want(204, "", "DELETE", "/api/account/devices", nil)
	phone.state("signed_out")
	b.state("signed_in")

	b.want(204, "", "PATCH", "/api/account", form{"name": " Jane  W "})
	b.want(422, "invalid", "PATCH", "/api/account", form{"name": ""})
	for path, change := range map[string]form{"/api/account/email": {"email": "new@example.com"}, "/api/account/password": {"password": next}} {
		change["current"] = "wrong password 1"
		if got := b.want(422, "invalid", "POST", path, change); got["field"] != "current" {
			t.Fatal(got)
		}
	}
	b.want(422, "invalid", "POST", "/api/account/email", form{"email": "nope", "current": password})
	b.want(204, "", "POST", "/api/account/email", form{"email": " New@example.com", "current": password})
	if got := b.want(422, "invalid", "POST", "/api/account/password", form{"password": "short", "current": password}); got["field"] != "password" {
		t.Fatal(got)
	}
	phone.signIn(200, "", "new@example.com", password)
	b.want(204, "", "POST", "/api/account/password", form{"password": next, "current": password})
	phone.state("signed_out")
	b.state("signed_in")
	phone.signIn(401, "wrong_password", "new@example.com", password)
	phone.signIn(200, "", "new@example.com", next)

	// An open browser cannot be used to guess the password.
	code := ""
	for range 12 {
		_, answer := b.send("POST", "/api/account/password", form{"password": next, "current": "wrong password 1"})
		code = answer["code"].(string)
	}
	if code != "slow_down" {
		t.Fatal(code)
	}
}

func TestDeviceNames(t *testing.T) {
	for agent, want := range map[string]string{
		"": "A browser",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36":                  "Chrome on Mac",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0":          "Edge on Windows",
		"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/28.0 Chrome/130.0.0.0 Mobile Safari/537.36":    "Samsung Internet on Android",
		"Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0":                                                                 "Firefox on Linux",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/140.0 Mobile/15E148 Safari/604.1": "Chrome on iPhone",
		"curl <script>": "A browser",
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("User-Agent", agent)
		if got := deviceName(r); got != want {
			t.Errorf("%q: %s, not %s", agent, got, want)
		}
	}
}
