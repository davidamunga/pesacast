package api

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/davidamunga/pesacast/server/internal/auth"
	"github.com/davidamunga/pesacast/server/internal/logs"
	"github.com/davidamunga/pesacast/server/internal/store"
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

// bare is a server with no owner. Its log goes to b, if there is one.
func bare(t *testing.T, b io.Writer) (http.Handler, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(t.Context(), store.Options{DataDir: dir, KeyFile: filepath.Join(dir, "secret.key")})
	must(t, err)
	t.Cleanup(func() { s.Close() })
	h, err := New(Options{Log: logs.New(b, slog.LevelInfo), In: in, Store: s, Pages: pages, Now: time.Now})
	must(t, err)
	return h, s
}

// in stands for package ingest, which has its own tests.
var in = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(299) })

// pages stands for package ui, which has its own tests.
var pages = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(298) })

func TestOnlyWhatIsLeftIsAPage(t *testing.T) {
	h, _ := bare(t, io.Discard)
	for path, want := range map[string]int{"/": 298, "/setup": 298, "/assets/a.js": 298, "/api/nothing": 404, "/healthz": 200, "/in": 299} {
		if got := ask(t, h, "GET", path).StatusCode; got != want {
			t.Errorf("%s: %d, want %d", path, got, want)
		}
	}
}

func TestHealthWhenTheDatabaseIsDown(t *testing.T) {
	var b bytes.Buffer
	h, s := bare(t, &b)
	s.Close()
	res := ask(t, h, "GET", "/healthz")
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 503 || !strings.Contains(b.String(), "database") {
		t.Fatal(res.StatusCode, string(body), b.String())
	}
}

func TestHealth(t *testing.T) {
	h, _ := bare(t, io.Discard)
	res := ask(t, h, "GET", "/healthz")
	if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal(res.StatusCode, res.Header)
	}
}

// The phone deletes a payment that is answered with a redirect or most 4xx codes, so none of these
// may reach the router.
func TestEveryPaymentAddressSkipsTheRouter(t *testing.T) {
	h, _ := bare(t, io.Discard)
	for _, p := range []string{"/in", "/in/", "/in/num_1", "/in/num_1/", "//in/num_1", "/in//num_1", "/./in/x", "/x/../in/y", "/in/%2e%2e/in/z", "/in/a/b/c"} {
		if res := ask(t, h, "POST", p); res.StatusCode != 299 {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
	}
	if got := ask(t, h, "GET", "/index").StatusCode; got != 298 {
		t.Fatal("/index is not a payment address, got", got)
	}
}

func TestLogsTheRouteAndNotTheAddress(t *testing.T) {
	var b bytes.Buffer
	h, _ := bare(t, &b)
	ask(t, h, "POST", "/in/s3cret?token=s3cret")
	ask(t, h, "S3CRET", "/s3cret")
	ask(t, h, "GET", "/healthz")
	got := b.String()
	if strings.Contains(strings.ToLower(got), "s3cret") || !strings.Contains(got, "route=/in/") || !strings.Contains(got, "status=299") {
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

// A stranger's network is turned away once it is refused too often. A phone that is accepted never
// counts, and when we cannot tell networks apart, no phone may suffer for it.
func TestRefusedPaymentsAreLimited(t *testing.T) {
	now, status := time.Now(), 401
	in := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
	v := &visitors{log: logs.New(io.Discard, slog.LevelInfo)}
	h := refusals(v, &auth.Limit{Burst: 100, Every: time.Second}, func() time.Time { return now }, in)
	send := func(from, forwarded string) int {
		r := httptest.NewRequest("POST", "/in/num_1", nil)
		if r.RemoteAddr = from + ":1"; forwarded != "" {
			r.Header.Set("X-Forwarded-For", forwarded)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if (w.Code == 429) != (w.Header().Get("Retry-After") == "1") {
			t.Fatal(w.Code, w.Header())
		}
		return w.Code
	}
	for _, status = range []int{200, 503} {
		for range 300 {
			send("203.0.113.1", "")
		}
	}
	status = 401
	for i := range 100 {
		if got := send("203.0.113.1", ""); got != 401 {
			t.Fatal(i, got)
		}
	}
	if send("203.0.113.1", "") != 429 || send("203.0.113.2", "") != 401 {
		t.Fatal("not limited, or limited for someone else")
	}
	now = now.Add(time.Second)
	if send("203.0.113.1", "") != 401 || send("203.0.113.1", "") != 429 {
		t.Fatal("should get one more try")
	}
	for range 200 {
		if send("203.0.113.7", "198.51.100.1") != 401 {
			t.Fatal("limited behind a proxy we do not know")
		}
	}
}
