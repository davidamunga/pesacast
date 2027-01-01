package ingest

import (
	"bytes"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/davidamunga/pesacast/server/internal/logs"
	"github.com/davidamunga/pesacast/server/internal/secret"
	"github.com/davidamunga/pesacast/server/internal/store"
)

var noon = time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)

type server struct {
	*Handler
	t        *testing.T
	log      bytes.Buffer
	business store.BusinessID
	dir      string
}

type device struct {
	number string
	store.NewSender
}

func TestMain(m *testing.M) {
	store.FlushDisk = false // package store tests it
	m.Run()
}

func start(t *testing.T) *server {
	dir := t.TempDir()
	db, err := store.Open(t.Context(), store.Options{DataDir: dir, KeyFile: filepath.Join(dir, "secret.key")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	b, err := db.CreateBusiness(t.Context(), "Test shop")
	if err != nil {
		t.Fatal(err)
	}
	s := &server{t: t, business: b.ID, dir: dir}
	s.Handler = &Handler{Store: db, Log: logs.New(&s.log, slog.LevelInfo), Now: func() time.Time { return noon }}
	return s
}

func (s *server) number() device {
	s.t.Helper()
	n, err := s.Store.AddNumber(s.t.Context(), s.business, "Till", "0700000000")
	if err != nil {
		s.t.Fatal(err)
	}
	return s.device(n.ID)
}

func (s *server) device(number string) device {
	s.t.Helper()
	d, err := s.Store.AddSender(s.t.Context(), s.business, number)
	if err != nil {
		s.t.Fatal(err)
	}
	return device{number, d}
}

func (s *server) stored() []store.StoredPayment {
	s.t.Helper()
	p, err := s.Store.PaymentsAfter(s.t.Context(), s.business, 0, 100)
	if err != nil {
		s.t.Fatal(err)
	}
	return p
}

func body(ref, direction string) string {
	return `{"schema_version":1,"source":"android","device_id":"d","exported_at":"2026-12-29T09:00:00Z","transactions":[` +
		`{"type":"mpesa_txn","direction":"` + direction + `","amount":500.0,"currency":"KES","from":"TEST SENDER","ref":"` + ref +
		`","time":"2026-12-29T11:59:00+03:00","balance":1000.0}],"count":1}`
}

const ping = `{"schema_version":1,"source":"android","device_id":"d","exported_at":"2026-12-29T09:00:00Z","test":true,"transactions":[],"count":0}`

// fromPhone builds a request as the Android app does, and fromDesktop as the desktop app does.
func fromPhone(d device, body string, at time.Time) *http.Request {
	r := fromDesktop(d, body)
	timestamp := strconv.FormatInt(at.Unix(), 10)
	r.Header.Set("X-PesaCast-Timestamp", timestamp)
	r.Header.Set("X-PesaCast-Signature", secret.Sign(d.Secret, timestamp, []byte(body)))
	return r
}

func fromDesktop(d device, body string) *http.Request {
	r := httptest.NewRequest("POST", "/in/"+d.number, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+d.Token)
	return r
}

func (s *server) send(r *http.Request) (int, string) {
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func (s *server) want(what string, r *http.Request, status int, says string) {
	s.t.Helper()
	got, text := s.send(r)
	if got != status || !strings.Contains(text, says) {
		s.t.Errorf("%s: %d %q, want %d %q", what, got, text, status, says)
	}
	// The phone shows the first line of a refusal, up to 100 characters.
	if first, _, _ := strings.Cut(text, "\n"); status >= 400 && (first == "" || len(first) > 100) {
		s.t.Errorf("%s: the phone would show %q", what, first)
	}
}

// The example that the Android app's tests and the reference receiver's tests use too.
func TestSignatureMatchesTheApps(t *testing.T) {
	if got := secret.Sign("s3cret", "1700000000", []byte(`{"a":1}`)); got != "v1=1698a50bc74d1ff1db85c4e0a5297c2ad9fdba245d5737cdb789e4cc6e098940" {
		t.Fatal(got)
	}
}

// One case for each row of the table in docs/plans/server.md.

func TestStoredOrAlreadyStored(t *testing.T) {
	s := start(t)
	d := s.number()
	s.want("new", fromPhone(d, body("EXP1", "received"), noon), 200, "")
	s.want("again", fromPhone(d, body("EXP1", "received"), noon), 200, "")
	if p := s.stored(); len(p) != 1 || p[0].Amount != 50000 || p[0].NumberID != d.number {
		t.Fatalf("%+v", p)
	}
}

func TestTestPing(t *testing.T) {
	s := start(t)
	d := s.number()
	s.want("test", fromPhone(d, ping, noon), 204, "")
	if len(s.stored()) != 0 {
		t.Fatal("a test was stored as a payment")
	}
	c, err := s.Store.Credentials(t.Context(), d.number)
	if err != nil || !c[0].MustSign {
		t.Fatal("a signed test counts as signing", err)
	}
}

func TestBadCredentials(t *testing.T) {
	s := start(t)
	d, other := s.number(), s.number()
	b := body("EXP1", "received")
	mix := func(address, token, secret device) *http.Request {
		return fromPhone(device{address.number, store.NewSender{Token: token.Token, Secret: secret.Secret}}, b, noon)
	}
	s.want("another number's token and secret", mix(d, other, other), 401, "not connected")
	s.want("wrong secret", mix(d, d, other), 401, "signing secret is wrong")
	s.want("no such number", fromPhone(device{"num_none", d.NewSender}, b, noon), 401, "not connected")
	s.want("nothing", httptest.NewRequest("POST", "/in/"+d.number, strings.NewReader(b)), 401, "not connected")
	changed := fromPhone(d, b, noon)
	changed.Body = io.NopCloser(strings.NewReader(body("EXP2", "received")))
	s.want("changed on the way", changed, 401, "secret is wrong")

	s.want("clock slow", fromPhone(d, b, noon.Add(-6*time.Minute)), 401, "clock is wrong")
	s.want("clock fast", fromPhone(d, b, noon.Add(6*time.Minute)), 401, "clock is wrong")
	s.want("clock nearly right", fromPhone(d, ping, noon.Add(-4*time.Minute)), 204, "")

	if err := s.Store.RevokeSender(t.Context(), s.business, d.ID); err != nil {
		t.Fatal(err)
	}
	s.want("revoked", fromPhone(d, b, noon), 401, "not connected")
	if len(s.stored()) != 0 {
		t.Fatal("something was stored")
	}
}

func TestSigning(t *testing.T) {
	s := start(t)
	phone := s.number()
	desktop := s.device(phone.number)
	s.want("desktop never signs", fromDesktop(desktop, body("EXP1", "received")), 200, "")
	onlySignature := fromPhone(phone, body("EXP1", "received"), noon)
	onlySignature.Header.Del("Authorization")
	s.want("a signature is enough", onlySignature, 200, "")
	if n := len(s.stored()); n != 1 {
		t.Fatal("the phone's and the desktop's copy should be one payment, got", n)
	}
	s.want("a leaked token is not", fromDesktop(phone, body("EXP2", "received")), 401, "used to sign")
	s.want("the desktop still works", fromDesktop(desktop, body("EXP3", "received")), 200, "")
}

func TestCannotSave(t *testing.T) {
	s := start(t)
	d := s.number()
	s.Store.Close()
	s.want("database gone", fromPhone(d, body("EXP1", "received"), noon), 503, "sent again")
}

// As when the disk is full: reading works and writing does not.
func TestCanReadButNotSave(t *testing.T) {
	s := start(t)
	d := s.number()
	db, err := sql.Open("sqlite", filepath.Join(s.dir, "pesacast.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`ALTER TABLE raw_events RENAME TO gone`); err != nil {
		t.Fatal(err)
	}
	s.want("payment", fromPhone(d, body("EXP1", "received"), noon), 503, "sent again")
	if len(s.stored()) != 0 {
		t.Fatal("stored half of it")
	}
	if _, err := db.Exec(`ALTER TABLE gone RENAME TO raw_events`); err != nil {
		t.Fatal(err)
	}
	s.want("payment, once it works again", fromPhone(d, body("EXP1", "received"), noon), 200, "")
}

func TestSetAsideButKept(t *testing.T) {
	s := start(t)
	d := s.number()
	newer := strings.Replace(body("EXP1", "received"), `n":1`, `n":2`, 1)
	s.want("newer format", fromPhone(d, newer, noon), 200, "")
	s.want("no code", fromPhone(d, body("", "received"), noon), 200, "")
	if len(s.stored()) != 0 || strings.Count(s.log.String(), "set aside") != 2 {
		t.Fatal(s.log.String())
	}
}

func TestCanNeverBeRead(t *testing.T) {
	s := start(t)
	d := s.number()
	s.want("not JSON", fromPhone(d, "hello", noon), 400, "could not be read")
	s.want("too big", fromPhone(d, strings.Repeat(" ", maxBody+1), noon), 413, "Send fewer")
	s.want("not JSON from a stranger", fromPhone(device{number: "num_none"}, "hello", noon), 401, "")
	cut := fromPhone(d, "", noon)
	cut.Body = io.NopCloser(iotest.ErrReader(errors.New("gone")))
	s.want("cut off", cut, 408, "in full")
}

func TestOtherPathsAreNeverARedirectOr404(t *testing.T) {
	s := start(t)
	d := s.number()
	for _, p := range []string{"/in", "/in/", "/in/" + d.number + "/", "//in/" + d.number, "/in//" + d.number, "/in/a/b", "/x/../in/" + d.number} {
		r := fromPhone(d, body("EXP1", "received"), noon)
		r.URL.Path = p
		s.want(p, r, 401, "not a PesaCast address")
	}
	r := fromPhone(d, "", noon)
	r.Method = "GET"
	s.want("opened in a browser", r, 401, "not a PesaCast address")
}

func TestATransferBetweenTwoOfYourNumbers(t *testing.T) {
	s := start(t)
	a, b := s.number(), s.number()
	s.want("sent", fromPhone(a, body("EXP1", "sent"), noon), 200, "")
	s.want("received", fromPhone(b, body("EXP1", "received"), noon), 200, "")
	if n := len(s.stored()); n != 2 {
		t.Fatal(n)
	}
}

func TestLogsHoldNothingPrivate(t *testing.T) {
	s := start(t)
	d := s.number()
	s.send(fromPhone(d, body("EXPREF", "received"), noon))
	s.send(fromPhone(d, "hello TEST SENDER", noon))
	s.send(fromPhone(d, strings.Replace(body("EXPREF", "received"), "500.0", `"500.0"`, 1), noon))
	s.Store.Close()
	s.send(fromPhone(d, body("EXPREF", "received"), noon))
	got := s.log.String()
	for _, private := range []string{"TEST SENDER", "EXPREF", "500", d.Token, d.Secret, "0700000000", "[hidden]"} {
		if strings.Contains(got, private) {
			t.Errorf("found %q in:\n%s", private, got)
		}
	}
	if !strings.Contains(got, "new=1") || !strings.Contains(got, d.ID) {
		t.Fatal(got)
	}
}

func TestCheckIn(t *testing.T) {
	s := start(t)
	d := s.number()
	state := func() *store.PhoneState {
		t.Helper()
		n, err := s.Store.Number(t.Context(), s.business, d.number)
		if err != nil {
			t.Fatal(err)
		}
		return n.State
	}
	with := func(phone string) string {
		return strings.Replace(ping, `"test":true`, `"test":true,"phone":`+phone, 1)
	}

	s.want("a plain test", fromPhone(d, ping, noon), 204, "")
	if state() != nil {
		t.Fatal("a test says nothing about the phone")
	}
	s.want("a check-in", fromPhone(d, with(`{"battery":64,"charging":true,"reads_messages":false,"waiting":3,"app_version":"0.16.0","later":1}`), noon), 204, "")
	if p := state(); p == nil || *p.Battery != 64 || !p.Charging || p.Reads || p.Unsent != 3 || p.Version != "0.16.0" || !p.Heard.Equal(noon) {
		t.Fatalf("%+v", p)
	}
	// It is on, whatever else it got wrong.
	for _, odd := range []string{`{}`, `{"battery":null,"waiting":null}`, `{"battery":101,"charging":"yes","waiting":-1,"app_version":"` + strings.Repeat("9", 33) + `"}`, `{"battery":"full","waiting":9999999,"app_version":5}`} {
		s.want(odd, fromPhone(d, with(odd), noon), 204, "")
		if p := state(); p == nil || p.Battery != nil || p.Charging || !p.Reads || p.Unsent != 0 || p.Version != "" {
			t.Fatalf("%s: %+v", odd, p)
		}
	}
	s.want("not signed", fromDesktop(d, with(`{}`)), 401, sayMustSign)
	if len(s.stored()) != 0 {
		t.Fatal("a check-in was stored as a payment")
	}
}

// The phone checks in only with a server that asks for it, on an answer that accepted something.
func TestAsksPhonesToCheckIn(t *testing.T) {
	s := start(t)
	d := s.number()
	for what, c := range map[string]struct {
		r    *http.Request
		asks string
	}{
		"test":    {fromPhone(d, ping, noon), "yes"},
		"payment": {fromPhone(d, body("EXP1", "received"), noon), "yes"},
		"refused": {fromPhone(d, ping, noon.Add(-time.Hour)), ""},
	} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, c.r)
		if got := w.Header().Get("X-PesaCast-Check-In"); got != c.asks {
			t.Errorf("%s: %q, want %q", what, got, c.asks)
		}
	}
}
