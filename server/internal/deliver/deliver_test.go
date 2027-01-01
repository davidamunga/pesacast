package deliver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/davidamunga/pesacast/server/internal/logs"
	"github.com/davidamunga/pesacast/server/internal/payment"
	"github.com/davidamunga/pesacast/server/internal/secret"
	"github.com/davidamunga/pesacast/server/internal/store"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

var noon = time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)

func TestMain(m *testing.M) {
	store.FlushDisk = false // package store tests it
	m.Run()
}

type shop struct {
	t        *testing.T
	store    *store.Store
	business store.BusinessID
	sender   string
	log      bytes.Buffer
	out      *Sender
}

func newShop(t *testing.T) *shop {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(t.Context(), store.Options{DataDir: dir, KeyFile: filepath.Join(dir, "secret.key")})
	must(t, err)
	t.Cleanup(func() { db.Close() })
	h := &shop{t: t, store: db}
	b, err := db.CreateBusiness(t.Context(), "Mama Njeri Stores")
	must(t, err)
	h.business = b.ID
	n, err := db.AddNumber(t.Context(), h.business, "Till A", "0712 345 678")
	must(t, err)
	sender, err := db.AddSender(t.Context(), h.business, n.ID)
	must(t, err)
	h.sender = sender.ID
	h.out = &Sender{Store: db, Log: logs.New(&h.log, slog.LevelInfo), Version: "1.2.3", AllowPrivate: true, Now: time.Now}
	return h
}

func (h *shop) pay(refs ...string) {
	h.t.Helper()
	var all []store.Payment
	for _, ref := range refs {
		balance := int64(1234567)
		all = append(all, store.Payment{Ref: ref, Time: noon, Direction: "received", Type: "mpesa_txn", Currency: "KES", Amount: 120050, Party: "JANE WANJIKU", Balance: &balance})
	}
	_, err := h.store.Record(h.t.Context(), h.business, store.Event{SenderID: h.sender, Source: "android", Device: "phone-1", At: noon, Payments: all})
	must(h.t, err)
}

// webhook adds one that is started.
func (h *shop) webhook(url string, a store.Access) string {
	h.t.Helper()
	id, _, err := h.store.AddWebhook(h.t.Context(), h.business, "Shop", url, a)
	must(h.t, err)
	must(h.t, h.store.StartWebhook(h.t.Context(), h.business, id, url))
	return id
}

func (h *shop) get(id string) store.Webhook {
	h.t.Helper()
	w, err := h.store.Webhook(context.WithoutCancel(h.t.Context()), h.business, id)
	must(h.t, err)
	return w
}

func (h *shop) run() {
	ctx, stop := context.WithCancel(h.t.Context())
	var done sync.WaitGroup
	done.Go(func() { h.out.Run(ctx) })
	h.t.Cleanup(func() { stop(); done.Wait() })
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never:", what)
		}
	}
}

// system is someone's own server. It answers with the statuses it is given, then with 200.
type system struct {
	*httptest.Server
	mu     sync.Mutex
	answer []int
	got    []*http.Request
	bodies [][]byte
}

func newSystem(t *testing.T, answer ...int) *system {
	s := &system{answer: answer}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.got, s.bodies = append(s.got, r), append(s.bodies, body)
		if len(s.answer) > 0 {
			status := s.answer[0]
			s.answer = s.answer[1:]
			w.Header().Set("Location", "/elsewhere")
			w.WriteHeader(status)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *system) refs() (all []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range s.bodies {
		var m struct{ Transactions []struct{ Ref string } }
		json.Unmarshal(b, &m)
		for _, x := range m.Transactions {
			all = append(all, x.Ref)
		}
	}
	return all
}

func TestSendsWhatThePhoneWouldHaveSent(t *testing.T) {
	h, s := newShop(t), newSystem(t)
	id := h.webhook(s.URL, store.Access{EveryNumber: true})
	full := h.webhook(s.URL, store.Access{EveryNumber: true, Balances: true})
	target, err := h.store.Target(t.Context(), h.business, id)
	must(t, err)
	if r := h.out.Test(t.Context(), target); !r.OK {
		t.Fatal(r)
	}
	h.pay("SLK4H7Q2ZP")
	h.run()
	until(t, "both arrive", func() bool { return !h.get(id).DeliveredAt.IsZero() && !h.get(full).DeliveredAt.IsZero() })

	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	schema, err := compiler.Compile("../../../docs/webhook-payload.schema.json")
	must(t, err)
	balances := 0
	for i, r := range s.got {
		var m map[string]any
		must(t, json.Unmarshal(s.bodies[i], &m))
		must(t, schema.Validate(m))
		if r.Header.Get("Content-Type") != "application/json" || r.Header.Get("User-Agent") != "PesaCast-Server/1.2.3" || r.Header.Get("X-PesaCast-Device-Id") != m["device_id"] {
			t.Fatal(r.Header)
		}
		if m["test"] == true {
			if i != 0 || len(m["transactions"].([]any)) != 0 || r.Header.Get("X-PesaCast-Signature") != secret.Sign(target.Secret, r.Header.Get("X-PesaCast-Timestamp"), s.bodies[i]) {
				t.Fatal(m)
			}
			continue
		}
		if r.Header.Get("Idempotency-Key") != "SLK4H7Q2ZP@2026-12-29T12:00:00+03:00@received" || m["device_id"] != "phone-1" || m["business"].(map[string]any)["name"] != "Mama Njeri Stores" {
			t.Fatal(r.Header, m)
		}
		x := m["transactions"].([]any)[0].(map[string]any)
		if x["amount"] != 1200.5 || x["number"].(map[string]any)["phone"] != "0712 345 678" || x["id"] == "" || !strings.Contains(string(s.bodies[i]), `"amount":1200.50`) {
			t.Fatal(x)
		}
		if _, ok := x["balance"]; ok {
			balances++
		}
	}
	if len(s.got) != 3 || balances != 1 {
		t.Fatal(len(s.got), balances)
	}
	for _, private := range []string{"JANE", "SLK4", "Mama", "1200", s.URL, target.Secret} {
		if strings.Contains(h.log.String(), private) {
			t.Fatal("the log holds", private)
		}
	}
}

func TestOneSlowSystemDoesNotHoldUpAnother(t *testing.T) {
	h, quick := newShop(t), newSystem(t)
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		<-release
	}))
	defer slow.Close()
	defer close(release)
	a, b := h.webhook(slow.URL, store.Access{EveryNumber: true}), h.webhook(quick.URL, store.Access{EveryNumber: true})
	h.run()
	h.pay("A1", "A2")
	h.pay("A3")
	until(t, "the quick one has all", func() bool { return h.get(b).Waiting == 0 })
	if got := quick.refs(); !slices.Equal(got, []string{"A1", "A2", "A3"}) || h.get(a).Waiting != 3 {
		t.Fatal(got)
	}
}

func TestWhatAnswersMean(t *testing.T) {
	for status, want := range map[int]struct {
		paused          string
		waiting, failed int
	}{
		200: {"", 0, 0}, 204: {"", 0, 0},
		302: {"", 2, 0}, 404: {"", 2, 0}, 429: {"", 2, 0}, 500: {"", 2, 0}, 530: {"", 2, 0},
		401: {store.PausedRefused, 2, 0}, 403: {store.PausedRefused, 2, 0},
		400: {"", 0, 1}, 422: {"", 0, 1},
	} {
		h, s := newShop(t), newSystem(t, status)
		id := h.webhook(s.URL, store.Access{EveryNumber: true})
		h.pay("A1", "A2")
		h.run()
		until(t, "it settles", func() bool {
			w := h.get(id)
			return w.Waiting == want.waiting && w.Failed == want.failed && (want.waiting == 0 || w.Tries == 1)
		})
		w := h.get(id)
		if w.Paused != want.paused || (want.waiting > 0) != (w.Status == status) {
			t.Fatal(status, w)
		}
		for _, r := range s.got {
			if r.URL.Path == "/elsewhere" {
				t.Fatal("it followed a redirect")
			}
		}
	}
}

func TestWhyItCouldNotBeReached(t *testing.T) {
	h := newShop(t)
	secure := httptest.NewTLSServer(http.NotFoundHandler())
	defer secure.Close()
	secure.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, 0)
	gone := httptest.NewServer(nil)
	gone.Close()
	local := newSystem(t)
	try := func(url, want string) {
		t.Helper()
		if r := h.out.Test(t.Context(), store.Target{Webhook: store.Webhook{ID: "whk_x", URL: url}}); r.OK || r.Problem != want {
			t.Fatal(url, r)
		}
	}
	try(secure.URL, ProblemCertificate)
	try(gone.URL, ProblemUnreachable)
	try("https://nothing.invalid", ProblemName)
	try("http://169.254.169.254/latest", ProblemNotAllowed)
	h.out = &Sender{Store: h.store, Now: time.Now}
	try(local.URL, ProblemNotAllowed)
	try(secure.URL, ProblemNotAllowed)
	try("https://localhost:1", ProblemNotAllowed) // a name, so only connecting shows it
	if len(local.got) != 0 {
		t.Fatal("it reached a private address")
	}
}

func TestAddresses(t *testing.T) {
	type answer struct{ https, http, httpsPrivate, httpPrivate bool }
	public, local, no := answer{true, false, true, false}, answer{false, false, true, true}, answer{}
	for ip, want := range map[string]answer{
		"41.90.0.1": public, "2a00:1450::1": public,
		"127.0.0.1": local, "10.1.2.3": local, "192.168.1.5": local, "172.17.0.1": local, "100.64.0.1": local, "0.250.250.254": local, "::1": local, "fd12::1": local,
		"::ffff:10.0.0.1": local, "64:ff9b::a00:1": local, "2002:a00:1::": local,
		"169.254.169.254": no, "::ffff:169.254.169.254": no, "fd00:ec2::254": no, "100.100.100.200": no, "168.63.129.16": no, "0.0.0.0": no, "::": no,
		"fe80::1": no, "224.0.0.1": no, "255.255.255.255": no,
	} {
		a := netip.MustParseAddr(ip)
		if got := (answer{may(a, false, false), may(a, false, true), may(a, true, false), may(a, true, true)}); got != want {
			t.Errorf("%s: %v, not %v", ip, got, want)
		}
	}
	for address, want := range map[string][2]bool{
		"https://shop.example/hook?x=1": {true, true}, "http://shop.example": {false, true}, "http://192.168.1.5:3000/x": {false, true},
		"https://10.0.0.1": {false, true}, "http://8.8.8.8": {false, false}, "https://a:b@shop.example": {}, "https://shop.example/#x": {},
		"ftp://shop.example": {}, "shop.example": {}, "": {}, "https://": {}, "https://169.254.169.254": {}, "https://x/" + strings.Repeat("a", 2000): {},
	} {
		if got := [2]bool{CheckURL(address, false) == nil, CheckURL(address, true) == nil}; got != want {
			t.Errorf("%s: %v, not %v", address, got, want)
		}
	}
}

func TestWhenItTriesAgainAndGivesUp(t *testing.T) {
	down := Result{Problem: ProblemUnreachable}
	var waits []time.Duration
	for tries := range 10 {
		waits = append(waits, judge(down, store.Webhook{Tries: tries}, noon).NextAt.Sub(noon))
	}
	if waits[0] != 5*time.Second || waits[1] != 10*time.Second || waits[9] != 15*time.Minute || !slices.IsSorted(waits) {
		t.Fatal(waits)
	}
	for _, c := range []struct {
		tries int
		since time.Duration
		want  string
	}{{99, 23 * time.Hour, ""}, {5, 48 * time.Hour, ""}, {19, 24 * time.Hour, store.PausedGaveUp}} {
		if got := judge(down, store.Webhook{Tries: c.tries, FailingSince: noon.Add(-c.since)}, noon); got.Pause != c.want || got.State != store.Waiting {
			t.Error(c, got)
		}
	}
}

func TestTriesAgainByItself(t *testing.T) {
	h, s := newShop(t), newSystem(t, 500)
	// Two hours pass between two looks at the clock, so that no wait is real.
	var mu sync.Mutex
	at := time.Now()
	h.out.Now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		at = at.Add(2 * time.Hour)
		return at
	}
	id := h.webhook(s.URL, store.Access{EveryNumber: true})
	h.pay("A1")
	h.run()
	until(t, "the second try", func() bool { return !h.get(id).DeliveredAt.IsZero() })
	if got := s.refs(); !slices.Equal(got, []string{"A1", "A1"}) || s.got[0].Header.Get("Idempotency-Key") != s.got[1].Header.Get("Idempotency-Key") {
		t.Fatal(got)
	}
}

func TestStoppingLetsAPaymentFinish(t *testing.T) {
	h := newShop(t)
	arrived, release := make(chan struct{}), make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		close(arrived)
		<-release
	}))
	defer slow.Close()
	id := h.webhook(slow.URL, store.Access{EveryNumber: true})
	h.pay("A1", "A2")
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { h.out.Run(ctx); close(done) }()
	<-arrived
	stop()
	close(release)
	<-done
	if w := h.get(id); w.Waiting != 1 || w.DeliveredAt.IsZero() {
		t.Fatal(w)
	}
}

func TestMoneyIsNotRounded(t *testing.T) {
	for cents, want := range map[int64]string{0: "0.00", 5: "0.05", 120050: "1200.50", -120005: "-1200.05", 9007199254740993: "90071992547409.93"} {
		if got := payment.Shillings(cents); got.String() != want {
			t.Error(cents, got)
		}
	}
}
