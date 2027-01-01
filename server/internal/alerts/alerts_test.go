package alerts

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/davidamunga/pesacast/server/internal/logs"
	"github.com/davidamunga/pesacast/server/internal/message"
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

// world is a server with one business, and a provider that takes its SMS.
type world struct {
	*Runner
	t        *testing.T
	business store.BusinessID
	sender   string
	to       string
	log      bytes.Buffer

	mu     sync.Mutex
	now    time.Time
	status int
	got    []string
	hold   chan struct{} // if set, the provider waits for it
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, now: noon, status: 200}
	dir := t.TempDir()
	s, err := store.Open(t.Context(), store.Options{DataDir: dir, KeyFile: filepath.Join(dir, "secret.key")})
	must(t, err)
	t.Cleanup(func() { s.Close() })
	provider := httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, r *http.Request) {
		var m map[string]string
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &m)
		w.mu.Lock()
		w.got = append(w.got, m["to"]+" "+m["text"])
		status, hold := w.status, w.hold
		w.mu.Unlock()
		if hold != nil {
			<-hold
		}
		out.WriteHeader(status)
	}))
	t.Cleanup(provider.Close)
	clock := func() time.Time { w.mu.Lock(); defer w.mu.Unlock(); return w.now }
	w.Runner = &Runner{Store: s, Mail: message.Service{Store: s, AllowPrivate: true, Now: clock}, Log: logs.New(&w.log, slog.LevelInfo), Now: clock}
	settings, err := json.Marshal(message.SMSSettings{HTTP: message.HTTP{URL: provider.URL, Format: message.JSON, Body: json.RawMessage(`{"to":"{to}","text":"{text}"}`), Numbers: message.Plain}})
	must(t, err)
	must(t, s.SetProvider(t.Context(), store.Provider{Kind: store.SMS, Adapter: message.AdapterHTTP, Settings: settings, Limit: 50}, noon))
	b, err := s.CreateBusiness(t.Context(), "Baraka Stores")
	must(t, err)
	n, err := s.AddNumber(t.Context(), b.ID, "Till A", "0700000000")
	must(t, err)
	d, err := s.AddSender(t.Context(), b.ID, n.ID)
	must(t, err)
	w.business, w.sender = b.ID, d.ID
	ids, err := s.AddRecipients(t.Context(), b.ID, store.Recipient{Kind: store.SMS, Name: "Amina", Address: "+254700000001"})
	must(t, err)
	w.to = ids[0]
	return w
}

func (w *world) set(change func()) { w.mu.Lock(); change(); w.mu.Unlock() }

func (w *world) sent() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string{}, w.got...)
}

func (w *world) alert(change func(*store.Alert)) string {
	w.t.Helper()
	a := store.Alert{Name: "Big", SMSLimit: 20, Actions: []store.Action{{Recipient: w.to, Text: "[business] got KES [amount] from [name] at [time]. Code [code]."}}}
	change(&a)
	id, err := w.Store.AddAlert(w.t.Context(), w.business, a, w.Now())
	must(w.t, err)
	return id
}

func (w *world) pay(ref string, paid time.Time, cents int64) {
	w.t.Helper()
	_, err := w.Store.Record(w.t.Context(), w.business, store.Event{SenderID: w.sender, At: w.Now(), Payments: []store.Payment{
		{Ref: ref, Time: paid, Direction: "received", Account: "till", Currency: "KES", Amount: cents, Party: "TEST [code] SENDER"}}})
	must(w.t, err)
}

// work is one round of the real thing.
func (w *world) work() {
	w.t.Helper()
	must(w.t, w.Match(w.t.Context()))
	must(w.t, w.Empty(w.t.Context(), w.t.Context(), store.SMS))
}

func (w *world) last(id string) store.LastMessage {
	w.t.Helper()
	a, err := w.Store.Alert(w.t.Context(), w.business, id)
	must(w.t, err)
	return a.Last
}

func TestAPaymentThatFitsSendsAnSMS(t *testing.T) {
	w := newWorld(t)
	least := int64(1_000_000)
	id := w.alert(func(a *store.Alert) { a.Lowest = &least })
	w.pay("SMALL", noon, 999_999)
	w.pay("BIG", noon.Add(-time.Minute), 1_250_050)
	w.work()
	w.work()
	if got := w.sent(); len(got) != 1 || got[0] != "254700000001 Baraka Stores got KES 12,500.50 from TEST [code] SENDER at 11:59. Code BIG." {
		t.Fatalf("%q", got)
	}
	if l := w.last(id); l.State != store.Sent {
		t.Fatal(l)
	}
	for _, private := range []string{"254700", "SENDER", "BIG", "12,500", "1250050", "Baraka", "Amina", string(w.business)} {
		if strings.Contains(w.log.String(), private) {
			t.Errorf("%s is in the log: %s", private, w.log.String())
		}
	}
	if !strings.Contains(w.log.String(), "alert="+id) {
		t.Error(w.log.String())
	}
}

func TestWhatIsTriedAgain(t *testing.T) {
	for status, want := range map[int]struct {
		state, problem string
		again          bool
	}{
		429: {"", "", true}, // it was surely not sent
		500: {store.Unsure, "no_receipt", false},
		400: {store.Failed, "refused", false},
		401: {store.Failed, "sign_in", false},
	} {
		w := newWorld(t)
		id := w.alert(func(*store.Alert) {})
		w.set(func() { w.status = status })
		w.pay("EXP1", noon, 100)
		w.work()
		if l := w.last(id); l.State != want.state || l.Problem != want.problem {
			t.Error(status, l)
		}
		w.set(func() { w.now = noon.Add(time.Minute) })
		w.work()
		if again := len(w.sent()) == 2; again != want.again {
			t.Error(status, "tried again:", again)
		}
		if !want.again {
			continue
		}
		// It goes on for an hour, and then says why.
		for range 20 {
			w.set(func() { w.now = w.now.Add(10 * time.Minute) })
			w.work()
		}
		if l := w.last(id); l.State != store.Failed || l.Problem != "refused" {
			t.Error(l)
		}
		if n := len(w.sent()); n < 5 || n > 12 {
			t.Error("tries:", n)
		}
		p, err := w.Store.Provider(t.Context(), store.SMS, noon)
		if must(t, err); p.Sent != 0 {
			t.Error("what was not sent counts", p.Sent)
		}
	}
}

func TestLateAndEarlierPaymentsSendNothing(t *testing.T) {
	w := newWorld(t)
	first := w.alert(func(*store.Alert) {})
	w.pay("LATE", noon.Add(-store.TooLate), 100)
	second := w.alert(func(a *store.Alert) { a.Name = "Later" })
	must(t, w.Store.PauseAlert(t.Context(), w.business, second))
	w.pay("OFF", noon, 100)
	w.set(func() { w.now = noon.Add(time.Second) })
	must(t, w.Store.StartAlert(t.Context(), w.business, second, w.Now()))
	w.work()
	if got := w.sent(); len(got) != 1 || !strings.Contains(got[0], "OFF") {
		t.Fatalf("%q", got)
	}
	if l := w.last(second); l.State != "" {
		t.Fatal("an alert that was off did something", l)
	}
	r, err := w.Store.AlertResults(t.Context(), w.business, first, true, 10)
	if err != nil || len(r) != 1 || r[0].Payment.Ref != "LATE" || r[0].Messages[0].Problem != store.ProblemLate {
		t.Fatal(r, err)
	}
}

func TestWhyNothingWasSent(t *testing.T) {
	for want, change := range map[string]func(w *world) error{
		store.ProblemNotSetUp: func(w *world) error { return w.Store.RemoveProvider(t.Context(), store.SMS) },
		store.ProblemLimit:    func(w *world) error { return w.Store.CountMessage(t.Context(), store.SMS, 50, 50, noon) },
	} {
		w := newWorld(t)
		id := w.alert(func(*store.Alert) {})
		must(t, change(w))
		w.pay("EXP1", noon, 100)
		w.work()
		if l := w.last(id); l.State != store.Failed || l.Problem != want || len(w.sent()) != 0 {
			t.Error(want, l)
		}
	}
}

func TestPaymentsNeverWaitForAProvider(t *testing.T) {
	w := newWorld(t)
	w.Now = time.Now
	w.Mail.Now = time.Now
	hold := make(chan struct{})
	w.set(func() { w.hold, w.now = hold, time.Now() })
	id := w.alert(func(*store.Alert) {})
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	w.pay("EXP1", time.Now(), 100)
	wait(t, func() bool { return len(w.sent()) == 1 })
	start := time.Now()
	w.pay("EXP2", time.Now(), 100)
	if took := time.Since(start); took > time.Second {
		t.Fatal("a payment waited", took)
	}
	// What is on its way may finish when the server stops, and the rest stays for later.
	stop()
	close(hold)
	<-done
	if l := w.last(id); l.State != store.Sent || len(w.sent()) != 1 {
		t.Fatal(l, w.sent())
	}
	go w.Run(t.Context())
	wait(t, func() bool { return len(w.sent()) == 2 })
}

func wait(t *testing.T, until func() bool) {
	t.Helper()
	for range 500 {
		if until() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("waited too long")
}

func TestTexts(t *testing.T) {
	p := Example(noon)
	p.Party = "  Jane\n[amount]  "
	if got := Fill("‘[Amount]’ [ name ] [time] [your number]", store.SMS, "Shop", p); got != "'1,000.00' Jane [amount] 12:00 Your number" {
		t.Error(got)
	}
	if got := Fill("‘[business]’", store.Email, "Shop", p); got != "‘Shop’" {
		t.Error(got)
	}
	for text, want := range map[string]string{"[amount] [code]": "", "[amout]": "[amout]", "[]": "[]", "a [b": "", "1] [2": ""} {
		if got := Unknown(text); got != want {
			t.Errorf("%s: %q", text, got)
		}
	}
	for cents, want := range map[int64]string{0: "0.00", 5: "0.05", 99_999: "999.99", 100_000: "1,000.00", 123_456_789: "1,234,567.89"} {
		if got := Amount(cents); got != want {
			t.Error(cents, got)
		}
	}
}

func TestTrying(t *testing.T) {
	paid := func(day int, party string) store.StoredPayment {
		p := Example(noon.AddDate(0, 0, day))
		p.Party = party
		return p
	}
	long := strings.Repeat("x", 80)
	a := store.Alert{SMSLimit: 2, Actions: []store.Action{{Text: strings.Repeat("a", 150) + "[name]"}, {Text: "[name]"}}}
	kinds := []string{store.SMS, store.Email}
	got := Try(a, kinds, "Shop", []store.StoredPayment{paid(0, "Jane"), paid(0, long), paid(-1, "Jane")}, noon)
	if len(got.Fits) != 3 || got.SMS != 4 || got.Emails != 3 || got.Most != 1 || got.Over != 2 {
		t.Errorf("%+v", got)
	}
	if got.Each[0].Low != 1 || got.Each[0].High != 2 || got.Each[1] != (Cost{Text: "Jane", Low: 1, High: 1}) {
		t.Errorf("%+v", got.Each)
	}
	none := Try(a, kinds, "Shop", nil, noon)
	if none.SMS != 0 || none.Each[1].Text != "Test Person" {
		t.Errorf("%+v", none)
	}
}
