package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBackups(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	got := b.want(200, "", "GET", "/api/settings", nil)
	if got["version"] != "1.2.3" || got["database"] != "sqlite" || got["address"] != "https://pay.example.co.ke" || got["address_fixed"] != true || len(got["backups"].([]any)) != 0 {
		t.Fatal(got)
	}
	made := b.want(200, "", "POST", "/api/backups", nil)
	if made["name"] != "pesacast-2026-12-29-1200.db" || made["at"] != "2026-12-29T12:00:00+03:00" {
		t.Fatal(made)
	}
	if got := b.want(200, "", "GET", "/api/settings", nil); len(got["backups"].([]any)) != 1 || got["backup_problem"] != nil {
		t.Fatal(got)
	}

	file := "/api/backups/" + made["name"].(string)
	b.want(403, "confirm", "GET", file, nil)
	b.want(422, "invalid", "POST", "/api/account/confirm", form{"current": "not this one"})
	b.want(403, "confirm", "GET", file, nil)
	b.want(204, "", "POST", "/api/account/confirm", form{"current": password})
	res, body := b.raw(file)
	kept, err := os.ReadFile(filepath.Join(s.dir, "backups", made["name"].(string)))
	must(t, err)
	if res.StatusCode != 200 || body != string(kept) || res.Header.Get("Content-Disposition") != `attachment; filename="pesacast-2026-12-29-1200.db"` {
		t.Fatal(res.StatusCode, len(body), len(kept), res.Header)
	}
	b.want(404, "not_found", "GET", "/api/backups/secret.key", nil)
	b.want(404, "not_found", "GET", "/api/backups/..%2Fpesacast.db", nil)

	// It counts for this browser only, and not for long.
	other := s.browser("203.0.113.9")
	other.want(200, "", "POST", "/api/session", form{"email": email, "password": password})
	other.want(403, "confirm", "GET", file, nil)
	s.now = s.now.Add(confirmLasts - time.Second)
	if res, _ := b.raw(file); res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
	s.now = s.now.Add(time.Second)
	b.want(403, "confirm", "GET", file, nil)

	if log := s.log.String(); strings.Contains(log, password) || strings.Contains(log, "pesacast-2026") || !strings.Contains(log, "a backup was downloaded") {
		t.Fatal(log)
	}
}

func TestSaysWhenABackupFailed(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	in := filepath.Join(s.dir, "backups")
	must(t, os.WriteFile(in, nil, 0o600)) // in the way of the folder
	b.want(503, "failed", "POST", "/api/backups", nil)
	must(t, os.Remove(in))
	if got := b.want(200, "", "GET", "/api/settings", nil); got["backup_problem"] != "failed" {
		t.Fatal(got)
	}
	b.want(200, "", "POST", "/api/backups", nil)
	if got := b.want(200, "", "GET", "/api/settings", nil); got["backup_problem"] != nil {
		t.Fatal(got)
	}
}

func TestPublicAddress(t *testing.T) {
	t.Parallel()
	_, b := ready(t)
	b.want(409, "fixed", "POST", "/api/settings/address", form{"address": "https://new.example.co.ke", "current": password})

	s := newSiteAt(t, "")
	b = s.browser("203.0.113.1")
	b.want(200, "", "POST", "/api/setup", form{"code": s.setupCode(), "name": "Jane", "email": email, "password": password})
	h := s.till("Mama Njeri Stores")
	if made := b.want(200, "", "POST", h.path("/numbers"), form{"name": "A", "phone": "1"}); made["address"] != "" {
		t.Fatal(made["address"])
	}
	for _, wrong := range []string{"", "http://pay.example.co.ke", "pay.example.co.ke", "https://pay.example.co.ke/shop", "https://a b"} {
		if no := b.want(422, "invalid", "POST", "/api/settings/address", form{"address": wrong, "current": password}); no["field"] != "address" {
			t.Fatal(wrong, no)
		}
	}
	if no := b.want(422, "invalid", "POST", "/api/settings/address", form{"address": "https://pay.example.co.ke", "current": "wrong"}); no["field"] != "current" {
		t.Fatal(no)
	}
	b.want(204, "", "POST", "/api/settings/address", form{"address": " https://pay.example.co.ke/ ", "current": password})
	if got := b.want(200, "", "GET", "/api/settings", nil); got["address"] != "https://pay.example.co.ke" || got["address_fixed"] != false {
		t.Fatal(got)
	}
	if made := b.want(200, "", "POST", h.path("/numbers"), form{"name": "B", "phone": "2"}); made["address"] != "https://pay.example.co.ke" {
		t.Fatal(made["address"])
	}
}

// github answers like GitHub does, for the check for updates.
func (s *site) github(t *testing.T) string {
	g := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `[{"tag_name":"pesacast-server@1.3.0"}]`)
	}))
	t.Cleanup(g.Close)
	return g.URL
}

func TestUpdates(t *testing.T) {
	t.Parallel()
	_, b := ready(t)
	now := func() map[string]any { return b.want(200, "", "GET", "/api/settings", nil)["updates"].(map[string]any) }
	if got := now(); got["automatic"] != true || got["newer"] != false || got["checked_at"] != nil {
		t.Fatal(got)
	}
	if got := b.want(200, "", "POST", "/api/settings/updates/check", nil); got["latest"] != "1.3.0" || got["newer"] != true || got["failed"] != false {
		t.Fatal(got)
	}
	b.want(422, "invalid", "POST", "/api/settings/updates", form{})
	b.want(204, "", "POST", "/api/settings/updates", map[string]any{"automatic": false})
	if got := now(); got["automatic"] != false || got["latest"] != "1.3.0" || got["checked_at"] != "2026-12-29T09:00:00Z" {
		t.Fatal(got)
	}
}
