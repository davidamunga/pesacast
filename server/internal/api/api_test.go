package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/davidamunga/pesacast/server/internal/logs"
)

func ask(t *testing.T, h http.Handler, method, target string) *http.Response {
	t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, "http://x/", strings.NewReader("{}"))
	u, err := r.URL.Parse("http://x" + target)
	if err != nil {
		t.Fatal(err)
	}
	r.URL = u
	h.ServeHTTP(w, r)
	return w.Result()
}

func up(context.Context) error { return nil }

func TestHealthWhenTheDatabaseIsDown(t *testing.T) {
	var b bytes.Buffer
	h := New(logs.New(&b, slog.LevelInfo), func(context.Context) error { return errors.New("s3cret") })
	res := ask(t, h, "GET", "/healthz")
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 503 || strings.Contains(string(body)+b.String(), "s3cret") || !strings.Contains(b.String(), "database") {
		t.Fatal(res.StatusCode, string(body), b.String())
	}
}

func TestHealth(t *testing.T) {
	h := New(logs.New(io.Discard, slog.LevelInfo), up)
	res := ask(t, h, "GET", "/healthz")
	if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal(res.StatusCode, res.Header)
	}
	if got := ask(t, h, "GET", "/nothing-here").StatusCode; got != 404 {
		t.Fatal(got)
	}
}

// The phone deletes a payment that is answered with a redirect or most 4xx codes.
func TestNoPaymentAddressIsEverRedirectedOrNotFound(t *testing.T) {
	h := New(logs.New(io.Discard, slog.LevelInfo), up)
	for _, p := range []string{"/in", "/in/", "/in/num_1", "/in/num_1/", "//in/num_1", "/in//num_1", "/./in/x", "/x/../in/y", "/in/%2e%2e/in/z", "/in/a/b/c"} {
		res := ask(t, h, "POST", p)
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode != 503 {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
		// The app shows the first line, up to 100 characters.
		if first, _, _ := strings.Cut(string(body), "\n"); first == "" || len(first) > 100 {
			t.Errorf("%s: %q", p, body)
		}
	}
	if got := ask(t, h, "GET", "/index").StatusCode; got != 404 {
		t.Fatal("/index is not a payment address, got", got)
	}
}

func TestLogsTheRouteAndNotTheAddress(t *testing.T) {
	var b bytes.Buffer
	h := New(logs.New(&b, slog.LevelInfo), up)
	ask(t, h, "POST", "/in/s3cret?token=s3cret")
	ask(t, h, "S3CRET", "/s3cret")
	ask(t, h, "GET", "/healthz")
	got := b.String()
	if strings.Contains(strings.ToLower(got), "s3cret") || !strings.Contains(got, "route=/in/") || !strings.Contains(got, "status=503") {
		t.Fatal(got)
	}
	if strings.Contains(got, "healthz") {
		t.Fatal("health checks would fill the log:", got)
	}
}

func TestACrashIsAnsweredAndItsValueIsNotLogged(t *testing.T) {
	var b bytes.Buffer
	h := observe(logs.New(&b, slog.LevelInfo), http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("s3cret") }))
	res := ask(t, h, "GET", "/")
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 500 || strings.Contains(string(body)+b.String(), "s3cret") {
		t.Fatal(res.StatusCode, string(body), b.String())
	}
	if !strings.Contains(b.String(), "TestACrashIsAnswered") || !strings.Contains(b.String(), "status=500") {
		t.Fatal("should say where it crashed:", b.String())
	}
}

func TestStreamingStillWorksThroughTheWrappers(t *testing.T) {
	flushed := make(chan error, 1)
	s := httptest.NewServer(observe(logs.New(io.Discard, slog.LevelInfo), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		flushed <- http.NewResponseController(w).Flush()
	})))
	defer s.Close()
	res, err := http.Get(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if err := <-flushed; err != nil {
		t.Fatal(err)
	}
}
