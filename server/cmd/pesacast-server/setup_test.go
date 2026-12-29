package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

func post(t *testing.T, url string, form map[string]string) (int, string) {
	t.Helper()
	b, _ := json.Marshal(form)
	res, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body)
}

var link = regexp.MustCompile(`https://pay\.example\.co\.ke/(setup|reset)#(\S+)`)

// Everything an owner does on the server itself, while it runs.
func TestSetupAndResetFromTheCommandLine(t *testing.T) {
	dir := t.TempDir()
	server := command(t, dir, "serve")
	var out, log output
	server.Stdout, server.Stderr = &out, &log
	p := begin(t, server, &log)

	ask := func(ok bool, args ...string) string {
		t.Helper()
		b, err := command(t, dir, args...).CombinedOutput()
		if (err == nil) != ok {
			t.Fatalf("%v: %s", args, b)
		}
		return string(b)
	}
	code := func(text, kind string) string {
		t.Helper()
		m := link.FindStringSubmatch(text)
		if m == nil || m[1] != kind {
			t.Fatalf("no %s link in %q", kind, text)
		}
		return m[2]
	}
	eventually(t, func() bool { return link.MatchString(out.String()) })
	printed := code(out.String(), "setup")
	if got := ask(false, "reset-owner"); !strings.Contains(got, "setup-link") {
		t.Fatal(got)
	}
	fresh := code(ask(true, "setup-link"), "setup")

	account := map[string]string{"code": printed, "name": "Jane", "email": "jane@example.com", "password": "correct horse battery"}
	if status, _ := post(t, p.address+"/api/setup", account); status != 410 {
		t.Fatal("the link from the start still works after a new one was made:", status)
	}
	account["code"] = fresh
	if status, body := post(t, p.address+"/api/setup", account); status != 200 {
		t.Fatal(status, body)
	}
	if got := ask(false, "setup-link"); !strings.Contains(got, "reset-owner") {
		t.Fatal(got)
	}

	ask(false, "reset-owner", "--email", "nobody@example.com")
	text := ask(true, "reset-owner", "--email", "Jane@example.com")
	text = text + ask(true, "reset-owner")
	if !strings.Contains(text, "jane@example.com") {
		t.Fatal(text)
	}
	all := link.FindAllStringSubmatch(text, -1)
	if status, _ := post(t, p.address+"/api/reset", map[string]string{"code": all[0][2], "password": "another long password"}); status != 410 {
		t.Fatal("the first reset link still works:", status)
	}
	if status, body := post(t, p.address+"/api/reset", map[string]string{"code": all[1][2], "password": "another long password"}); status != 200 {
		t.Fatal(status, body)
	}
	for password, want := range map[string]int{"correct horse battery": 401, "another long password": 200} {
		if status, _ := post(t, p.address+"/api/session", map[string]string{"email": "jane@example.com", "password": password}); status != want {
			t.Fatal(password, status)
		}
	}
	for _, secret := range []string{printed, fresh, all[1][2], "jane"} {
		if strings.Contains(log.String(), secret) {
			t.Fatal("a secret is in the log")
		}
	}

	server.Process.Kill()
	server.Wait()
	var out2, log2 output
	again := command(t, dir, "serve")
	again.Stdout, again.Stderr = &out2, &log2
	p = begin(t, again, &log2)
	if status, _ := post(t, p.address+"/api/session", account); status != 401 { // it answers, so it is past the start
		t.Fatal(status)
	}
	if out2.String() != "" {
		t.Fatal("offers setup again after it was done:", out2.String())
	}
}

func postAs(t *testing.T, url, token, body string) (int, string) {
	t.Helper()
	r, _ := http.NewRequest("POST", url, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}
