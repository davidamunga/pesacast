package api

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/davidamunga/pesacast/server/internal/logs"
	"github.com/davidamunga/pesacast/server/internal/payment"
	"github.com/davidamunga/pesacast/server/internal/store"
)

type till struct {
	*site
	business store.BusinessID
	number   store.Number
	sender   store.NewSender
}

func (s *site) till(name string) till {
	s.t.Helper()
	b, err := s.store.CreateBusiness(s.t.Context(), name)
	must(s.t, err)
	n, err := s.store.AddNumber(s.t.Context(), b.ID, "Till A", "0712345678")
	must(s.t, err)
	d, err := s.store.AddSender(s.t.Context(), b.ID, n.ID)
	must(s.t, err)
	return till{s, b.ID, n, d}
}

func (h till) path(rest string) string { return "/api/businesses/" + string(h.business) + rest }

func (h till) receive(change ...func(*store.Payment)) {
	h.t.Helper()
	var all []store.Payment
	for i, c := range change {
		p := store.Payment{Ref: fmt.Sprintf("EXP%07d", i), Time: h.now, Direction: "received", Type: "mpesa_txn", Currency: "KES", Amount: 50_000, Party: "TEST SENDER"}
		c(&p)
		all = append(all, p)
	}
	_, err := h.store.Record(h.t.Context(), h.business, store.Event{SenderID: h.sender.ID, At: h.now, Payments: all})
	must(h.t, err)
}

func as(ref string) func(*store.Payment) { return func(p *store.Payment) { p.Ref = ref } }

func (b *browser) raw(path string) (*http.Response, string) {
	b.t.Helper()
	res, _ := b.send("GET", path, nil)
	return res, b.last
}

func TestPayments(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	h, other := s.till("Mama Njeri Stores"), s.till("Baraka Hardware")
	other.receive(as("THEIRS"))
	list := func(query string) (refs string, more bool, last string) {
		t.Helper()
		got := b.want(200, "", "GET", h.path("/payments"+query), nil)
		for _, p := range got["payments"].([]any) {
			p := p.(map[string]any)
			refs += p["ref"].(string) + " "
			last = p["id"].(string)
		}
		return strings.TrimSpace(refs), got["more"].(bool), last
	}
	if refs, more, _ := list(""); refs != "" || more {
		t.Fatal(refs, more)
	}
	b.want(200, "", "GET", h.path("/totals"), nil) // lists, not null

	many := make([]func(*store.Payment), pageSize)
	for i := range many {
		many[i] = func(p *store.Payment) { p.Time = p.Time.Add(-time.Duration(i+1) * time.Hour) }
	}
	balance, cost := int64(4_831_000), int64(0)
	h.receive(append(many, func(p *store.Payment) {
		p.Ref, p.Direction, p.Party, p.Balance, p.Cost = "SENT", "sent", "KPLC Prepaid", &balance, &cost
	})...)
	refs, more, last := list("")
	if !strings.HasPrefix(refs, "SENT EXP0000000 ") || strings.Count(refs, " ") != pageSize-1 || !more {
		t.Fatal(refs, more)
	}
	if refs, more, _ = list("?before=" + last); refs != "EXP0000024" || more {
		t.Fatal(refs, more)
	}
	if refs, _, _ = list("?show=out"); refs != "SENT" {
		t.Fatal(refs)
	}
	if refs, _, _ = list("?show=moved"); refs != "" {
		t.Fatal(refs)
	}
	if refs, more, _ = list("?show=in&number=" + h.number.ID); strings.Contains(refs, "SENT") || more {
		t.Fatal(refs, more)
	}
	if refs, _, _ = list("?number=" + other.number.ID); refs != "" {
		t.Fatal(refs)
	}

	found := b.want(200, "", "POST", h.path("/payments/search"), form{"text": "kplc"})["payments"].([]any)
	if len(found) != 1 {
		t.Fatal(found)
	}
	id := found[0].(map[string]any)["id"].(string)
	one := b.want(200, "", "GET", h.path("/payments/"+id), nil)
	if one["balance"] != 4_831_000.0 || one["cost"] != 0.0 || one["amount"] != 50_000.0 || one["time"] != "2026-12-29T09:00:00Z" {
		t.Fatal(one)
	}
	b.want(400, "bad_request", "POST", h.path("/payments/search"), nil)

	// Someone else's, or nobody's.
	b.want(404, "not_found", "GET", other.path("/payments/"+id), nil)
	for _, rest := range []string{"/payments", "/payments.csv", "/payments/" + id, "/totals", "/live", "/numbers"} {
		b.want(404, "not_found", "GET", "/api/businesses/biz_none"+rest, nil)
	}
	b.want(404, "not_found", "POST", "/api/businesses/biz_none/payments/search", form{"text": "x"})
}

func TestNumbersSayWhenTheirPhoneWasHeard(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	h := s.till("Mama Njeri Stores")
	if _, body := b.raw(h.path("/numbers")); strings.Contains(body, "heard_at") || !strings.Contains(body, "Till A") {
		t.Fatal(body)
	}
	must(t, s.store.Heard(t.Context(), h.business, h.sender.ID, s.now, false))
	if _, body := b.raw(h.path("/numbers")); !strings.Contains(body, `"heard_at":"2026-12-29T09:00:00Z"`) {
		t.Fatal(body)
	}
}

func TestNumbersSayWhenTheirPhoneIsOffline(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	h := s.till("Mama Njeri Stores")
	must(t, s.store.Heard(t.Context(), h.business, h.sender.ID, s.now, false))
	if _, body := b.raw(h.path("/numbers")); strings.Contains(body, "phone_state") {
		t.Fatal("nobody knows how a phone is that never checks in", body)
	}
	battery := 6
	must(t, s.store.CheckIn(t.Context(), h.business, h.sender.ID, s.now, false, store.PhoneState{Battery: &battery, Reads: true, Unsent: 2, Version: "0.16.0"}))
	says := func(offline string) {
		t.Helper()
		want := `"phone_state":{"offline":` + offline + `,"heard_at":"2026-12-29T09:00:00Z","battery":6,"charging":false,"reads_messages":true,"unsent":2,"app_version":"0.16.0"}`
		for _, path := range []string{"/numbers", "/numbers/" + h.number.ID} {
			if _, body := b.raw(h.path(path)); !strings.Contains(body, want) {
				t.Errorf("%s: %s, want %s", path, body, want)
			}
		}
	}
	s.now = s.now.Add(45 * time.Minute)
	says("false") // two check-ins may be late
	s.now = s.now.Add(time.Second)
	says("true")
}

func TestTodayIsADayInKenya(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	h := s.till("Mama Njeri Stores")
	s.now = time.Date(2026, 12, 29, 0, 30, 0, 0, payment.Nairobi) // still the 28th in UTC
	at := func(ref string, when time.Time) func(*store.Payment) {
		return func(p *store.Payment) { p.Ref, p.Time = ref, when }
	}
	h.receive(at("NOW", s.now), at("YESTERDAY", s.now.Add(-time.Hour)), at("LASTWEEK", s.now.AddDate(0, 0, -7)))
	got := b.want(200, "", "GET", h.path("/totals"), nil)
	if got["received"] != 50_000.0 || got["accounts"].([]any)[0].(map[string]any)["count"] != 1.0 || got["before_so_far"] != 0.0 || got["before"].([]any)[0] != 50_000.0 || got["latest"].(map[string]any)["ref"] != "NOW" {
		t.Fatal(got)
	}
	for period, days := range map[string]int{"week": 7, "month": 30} {
		got := b.want(200, "", "GET", h.path("/totals?period="+period), nil)
		sums := got["sums"].([]any)
		if len(sums) != days || sums[days-1] != 50_000.0 || sums[days-2] != 50_000.0 || got["accounts"].([]any)[0].(map[string]any)["count"].(float64) < 2 {
			t.Fatal(got)
		}
	}
	if _, body := b.raw(h.path("/payments.csv?day=today")); !strings.Contains(body, "NOW") || strings.Contains(body, "YESTERDAY") {
		t.Fatal(body)
	}
}

func TestCSV(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	h := s.till("Mama Njeri Stores")
	names := []string{`=HYPERLINK("http://evil.example")`, "+254700", "-1+1", "@SUM(A1)", "\t=1", "  =1", "Émile, \"Jr\"", "Jane"}
	var all []func(*store.Payment)
	for i, name := range names {
		all = append(all, func(p *store.Payment) { p.Party, p.Time = name, p.Time.Add(-time.Duration(i)*time.Minute) })
	}
	all[7] = func(p *store.Payment) {
		fee, balance := int64(5), int64(-120)
		p.Party, p.Direction, p.Amount, p.Cost, p.Balance, p.Time = "Jane", "sent", 123_456, &fee, &balance, p.Time.Add(-time.Hour)
	}
	h.receive(all...)
	res, body := b.raw(h.path("/payments.csv"))
	if res.Header.Get("Content-Disposition") != `attachment; filename="pesacast-payments-all.csv"` {
		t.Fatal(res.Header)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, "\uFEFF"))).ReadAll()
	if err != nil || len(rows) != len(names)+1 {
		t.Fatal(rows, err)
	}
	for i, name := range names {
		if i < 6 {
			name = "'" + name
		}
		if rows[i+1][3] != name {
			t.Errorf("%q, not %q", rows[i+1][3], name)
		}
	}
	if got := strings.Join(rows[8], "|"); got != "2026-12-29|11:00:00|EXP0000007|Jane|sent||1234.56|0.05|-1.20|KES|Till A|M-PESA|" {
		t.Fatal(got)
	}

	h.receive(func(p *store.Payment) {
		p.Ref, p.Party, p.Direction, p.Account, p.Amount, p.Time = "MOVED", "Head office", "settlement_out", "till", 700, p.Time.Add(time.Hour)
	})
	if _, body = b.raw(h.path("/payments.csv?account=till")); strings.Count(body, "\r\n") != 2 || !strings.HasSuffix(body, ",settled to head office,,,,,KES,Till A,Till,7.00\r\n") {
		t.Fatal(body)
	}

	// Longer than one read from the database.
	long := make([]func(*store.Payment), csvPage)
	for i := range long {
		long[i] = as(fmt.Sprintf("L%d", i))
	}
	h.receive(long...)
	if _, body = b.raw(h.path("/payments.csv")); strings.Count(body, "\r\n") != 1+len(names)+1+csvPage {
		t.Fatal(strings.Count(body, "\r\n"))
	}
}

func TestLive(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	stopping := make(chan struct{})
	handler, err := New(Options{Log: logs.New(io.Discard, slog.LevelInfo), In: in, Store: s.store, Pages: pages, Now: func() time.Time { return s.now }, Stopping: stopping})
	must(t, err)
	server := httptest.NewServer(handler)
	defer server.Close()
	h, other := s.till("Mama Njeri Stores"), s.till("Baraka Hardware")
	r, err := http.NewRequestWithContext(t.Context(), "GET", server.URL+h.path("/live"), nil)
	must(t, err)
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: b.cookies[sessionCookie]})
	res, err := http.DefaultClient.Do(r)
	must(t, err)
	defer res.Body.Close()
	if got := res.Header.Get("Content-Type"); res.StatusCode != 200 || got != "text/event-stream" {
		t.Fatal(res.StatusCode, got)
	}
	lines := bufio.NewScanner(res.Body)
	next := func() string {
		for lines.Scan() {
			if lines.Text() != "" {
				return lines.Text()
			}
		}
		return "the end"
	}
	if got := next(); got != "retry: 2000" {
		t.Fatal(got)
	}
	other.receive(as("THEIRS"))
	h.receive(as("SECRET"))
	if a, b := next(), next(); a != "event: changed" || b != "data: 1" {
		t.Fatal(a, b)
	}
	close(stopping)
	if got := next(); got != "the end" { // so theirs was not told, and the server is not held up
		t.Fatal(got)
	}
}

func TestPaymentsAreNotInTheLog(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	h := s.till("S3cret Shop")
	h.receive(as("S3CRET1"))
	b.want(200, "", "POST", h.path("/payments/search"), form{"text": "s3cret"})
	b.raw(h.path("/payments.csv?number=s3cret"))
	b.raw(h.path("/payments"))
	b.want(404, "not_found", "GET", h.path("/payments/s3cret"), nil)
	if got := s.log.String(); strings.Contains(strings.ToLower(got), "s3cret") || strings.Contains(got, string(h.business)) || !strings.Contains(got, "/payments/{payment}") {
		t.Fatal(got)
	}
}
