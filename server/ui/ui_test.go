package ui

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

var built = fstest.MapFS{
	"index.html":       {Data: []byte(`<meta property="csp-nonce" nonce="PAGE_NONCE"><script src="/assets/a-1.js" nonce="PAGE_NONCE"></script>`)},
	"favicon.png":      {Data: []byte("\x89PNG\r\n\x1a\n")},
	"assets/a-1.js":    {Data: []byte("console.log(1)")},
	"assets/a-1.woff2": {Data: []byte("wOF2")},
}

func get(h http.Handler, method, path string, headers ...string) (*http.Response, string) {
	r := httptest.NewRequest(method, path, nil)
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	body, _ := io.ReadAll(w.Result().Body)
	return w.Result(), string(body)
}

func TestEveryPageHasItsOwnNonce(t *testing.T) {
	h := serve(built)
	seen := map[string]bool{}
	for _, path := range []string{"/", "/setup", "/sign-in", "/reset", "/setup"} {
		res, body := get(h, "GET", path)
		policy := res.Header.Get("Content-Security-Policy")
		m := regexp.MustCompile(`style-src 'self' 'nonce-([A-Z2-7]{26})'`).FindStringSubmatch(policy)
		if res.StatusCode != 200 || m == nil {
			t.Fatalf("%s: %d, policy %q", path, res.StatusCode, policy)
		}
		if seen[m[1]] {
			t.Errorf("%s: a nonce was used twice", path)
		}
		seen[m[1]] = true
		if strings.Count(body, `nonce="`+m[1]+`"`) != 2 || strings.Contains(body, nonceMark) {
			t.Errorf("%s: the page does not hold the policy's nonce: %s", path, body)
		}
		if strings.Contains(policy, "unsafe") || !strings.HasPrefix(policy, "default-src 'none'; script-src 'self';") {
			t.Errorf("%s: the policy is too open: %s", path, policy)
		}
		if got := res.Header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control is %q", path, got)
		}
	}
}

func TestFiles(t *testing.T) {
	h := serve(built)
	for path, want := range map[string]struct {
		status      int
		cache, kind string
	}{
		"/assets/a-1.js":    {200, "public, max-age=31536000, immutable", "text/javascript; charset=utf-8"},
		"/assets/a-1.woff2": {200, "public, max-age=31536000, immutable", "font/woff2"},
		"/favicon.png":      {200, "", "image/png"},
		"/assets/a-0.js":    {404, "no-store", "text/plain; charset=utf-8"}, // from an older version
		"/assets":           {404, "no-store", "text/plain; charset=utf-8"},
		"/assets/":          {404, "no-store", "text/plain; charset=utf-8"},
		"/index.html":       {404, "no-store", "text/plain; charset=utf-8"}, // would show the mark, not a nonce
		"/wp-login.php":     {404, "no-store", "text/plain; charset=utf-8"},
	} {
		res, _ := get(h, "GET", path)
		if res.StatusCode != want.status || res.Header.Get("Cache-Control") != want.cache || res.Header.Get("Content-Type") != want.kind {
			t.Errorf("%s: %d %q %q", path, res.StatusCode, res.Header.Get("Cache-Control"), res.Header.Get("Content-Type"))
		}
	}
	if res, _ := get(h, "POST", "/sign-in"); res.StatusCode != 405 {
		t.Errorf("POST to a page: %d, want 405", res.StatusCode)
	}
}

func TestScriptsAreCompressed(t *testing.T) {
	h := serve(built)
	res, body := get(h, "GET", "/assets/a-1.js", "Accept-Encoding", "gzip, br")
	if res.Header.Get("Content-Encoding") != "gzip" || res.Header.Get("Vary") != "Accept-Encoding" {
		t.Fatalf("not compressed: %v", res.Header)
	}
	z, err := gzip.NewReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if plain, _ := io.ReadAll(z); string(plain) != "console.log(1)" {
		t.Errorf("got %q", plain)
	}
	if res, body := get(h, "GET", "/assets/a-1.js"); res.Header.Get("Content-Encoding") != "" || body != "console.log(1)" {
		t.Errorf("compressed for someone who did not ask: %q", body)
	}
}

func TestWithoutABuild(t *testing.T) {
	if res, body := get(serve(fstest.MapFS{}), "GET", "/"); res.StatusCode != 503 || !strings.Contains(body, "build:ui") {
		t.Errorf("%d %q", res.StatusCode, body)
	}
	Handler() // whatever is in dist, it does not crash
}
