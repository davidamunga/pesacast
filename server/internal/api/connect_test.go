package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPhoneConnectsWithASetupLink(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	h := s.till("Mama Njeri Stores")
	made := b.want(200, "", "POST", h.path("/numbers"), form{"name": "Moi Avenue", "phone": "0712 345 678"})
	if made["connect_seconds"] != 600.0 {
		t.Fatal(made["connect_seconds"])
	}
	phone := s.browser("203.0.113.20") // which has not signed in
	ask := func(status int, code string, claim string) map[string]any {
		t.Helper()
		refusal := ""
		if status == 410 {
			refusal = "link_ended"
		} else if status != 200 {
			refusal = "bad_request"
		}
		return phone.want(status, refusal, "POST", "/connect", form{"code": code, "claim": claim})
	}
	code := made["connect_code"].(string)
	ask(410, "K7QF2M9DX4TRB8WN3HPC", "phone")
	ask(400, code, "")
	ask(400, "", "phone")
	ask(400, code, strings.Repeat("x", 201))
	for range 2 {
		got := ask(200, code, "phone")
		if got["address"] != "https://pay.example.co.ke"+made["path"].(string) || got["token"] != made["token"] || got["secret"] != made["secret"] {
			t.Fatal("not what the phone needs")
		}
	}
	ask(410, code, "someone else")

	again := b.want(200, "", "POST", h.path("/numbers/"+made["number"].(string)+"/replace"), nil)
	ask(410, code, "phone") // the new code ended it
	ask(200, again["connect_code"].(string), "phone")

	for _, private := range []string{code, again["connect_code"].(string), made["token"].(string), made["secret"].(string), "203.0.113.20"} {
		if strings.Contains(s.log.String(), private) {
			t.Fatal("something private is in the log")
		}
	}
	if !strings.Contains(s.log.String(), "a phone used a setup link") {
		t.Fatal("nothing in the log")
	}
}

func TestGuessingAtSetupLinksIsSlowed(t *testing.T) {
	t.Parallel()
	s, _ := ready(t)
	try := func() int {
		r := httptest.NewRequest("POST", "/connect", strings.NewReader(`{"code":"none","claim":"x"}`))
		r.Header.Set("Content-Type", "application/json")
		r.RemoteAddr = "203.0.113.21:1000"
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, r)
		return w.Code
	}
	for range 20 {
		if got := try(); got != http.StatusGone {
			t.Fatal(got)
		}
	}
	if got := try(); got != http.StatusTooManyRequests {
		t.Fatal(got)
	}
}
