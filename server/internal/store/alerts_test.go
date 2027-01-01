package store

import (
	"errors"
	"testing"
	"time"
)

func addRecipient(t *testing.T, s *Store, h shop, kind, address string) Recipient {
	t.Helper()
	ids, err := s.AddRecipients(t.Context(), h.business, Recipient{Kind: kind, Name: "Amina", Address: address})
	must(t, err)
	r, err := s.Recipient(t.Context(), h.business, ids[0])
	must(t, err)
	return r
}

func addAlert(t *testing.T, s *Store, h shop, to ...Recipient) Alert {
	t.Helper()
	a := Alert{Name: "Big", SMSLimit: 3}
	for _, r := range to {
		a.Actions = append(a.Actions, Action{r.ID, "[amount]"})
	}
	id, err := s.AddAlert(t.Context(), h.business, a, noon.Add(-time.Hour))
	must(t, err)
	a, err = s.Alert(t.Context(), h.business, id)
	must(t, err)
	return a
}

// queue stands for package alerts, which has its own tests.
func queue(t *testing.T, s *Store, a Alert, to ...Recipient) Note {
	t.Helper()
	n, err := s.NextNote(t.Context())
	must(t, err)
	var all []Message
	for _, r := range to {
		all = append(all, Message{AlertID: a.ID, Recipient: r, Text: "KES 500.00", Parts: 1, Ends: noon.Add(TooLate)})
	}
	must(t, s.MakeMessages(t.Context(), n.Business, n.PaymentID, all, noon))
	return n
}

func TestWhichPaymentsFit(t *testing.T) {
	cents := func(v int64) *int64 { return &v }
	evening := time.Date(2026, 12, 29, 17, 0, 0, 0, time.UTC) // 20:00 in Kenya
	p := StoredPayment{NumberID: "num_1", Payment: Payment{Time: evening, Direction: "received", Account: "till", Amount: 50_000, Party: "JANE Wanjiru"}}
	went := func(direction string) StoredPayment { q := p; q.Direction = direction; return q }
	at := func(hour int) StoredPayment {
		q := p
		q.Time = evening.Add(time.Duration(hour-20) * time.Hour)
		return q
	}
	for name, c := range map[string]struct {
		alert Alert
		p     StoredPayment
		want  bool
	}{
		"everything":        {Alert{}, p, true},
		"in, for out":       {Alert{Out: true}, p, false},
		"out, for in":       {Alert{}, went("sent"), false},
		"out":               {Alert{Out: true}, went("sent"), true},
		"a new kind of out": {Alert{Out: true}, went("something"), true},
		"a deposit":         {Alert{}, went("deposited"), false},
		"a settlement":      {Alert{Out: true}, went("settlement_out"), false},
		"a reversal":        {Alert{Out: true}, went("reversed"), false},
		"at the lowest":     {Alert{Lowest: cents(50_000)}, p, true},
		"below":             {Alert{Lowest: cents(50_001)}, p, false},
		"at the highest":    {Alert{Highest: cents(50_000)}, p, true},
		"above":             {Alert{Highest: cents(49_999)}, p, false},
		"its till":          {Alert{Account: "till"}, p, true},
		"not its account":   {Alert{Account: "mpesa"}, p, false},
		"not its number":    {Alert{NumberID: "num_2"}, p, false},
		"the name":          {Alert{Word: "jane w"}, p, true},
		"another name":      {Alert{Word: "john"}, p, false},
		"from its hour":     {Alert{From: 20, To: 6}, p, true},
		"past midnight":     {Alert{From: 20, To: 6}, at(5), true},
		"until its hour":    {Alert{From: 20, To: 6}, at(6), false},
		"in the day":        {Alert{From: 8, To: 20}, at(19), true},
		"after the day":     {Alert{From: 8, To: 20}, p, false},
		"all but one":       {Alert{Word: "jane", Lowest: cents(1), Account: "mpesa"}, p, false},
	} {
		if got := c.alert.Fits(c.p); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestAMessageGoesOutOnce(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s, ctx := open(t, o), t.Context()
		h := newShop(t, s)
		record(t, s, h, pay("EXP0"))
		if _, err := s.NextNote(ctx); !errors.Is(err, ErrNotFound) {
			t.Fatal("a note without an alert", err)
		}
		mail, sms := addRecipient(t, s, h, Email, "a@example.com"), addRecipient(t, s, h, SMS, "+254700000001")
		a := addAlert(t, s, h, mail, sms)
		if len(a.Actions) != 2 || a.Actions[0].Recipient != mail.ID || a.Paused != "" || a.Last.State != "" {
			t.Fatal(a)
		}
		select {
		case <-s.AlertWork():
		default:
		}
		record(t, s, h, pay("EXP1"))
		record(t, s, h, pay("EXP1")) // the phone sent it twice
		<-s.AlertWork()
		n := queue(t, s, a, mail, sms)
		if err := s.MakeMessages(ctx, n.Business, n.PaymentID, nil, noon); !errors.Is(err, ErrNotFound) {
			t.Fatal("matched twice", err)
		}

		// SMS waits for its own time.
		m, err := s.ClaimMessage(ctx, SMS, noon)
		must(t, err)
		if m.Recipient != (Recipient{ID: sms.ID, Kind: SMS, Name: "Amina", Address: "+254700000001"}) || m.Text != "KES 500.00" || m.AlertName != "Big" {
			t.Fatal(m)
		}
		_, err = s.ClaimMessage(ctx, SMS, noon)
		wantNotFound(t, err)
		must(t, s.SettleMessage(ctx, m, Attempt{State: Waiting, Problem: "timeout", NextAt: noon.Add(time.Minute)}, noon))
		_, err = s.ClaimMessage(ctx, SMS, noon)
		wantNotFound(t, err)
		if next, err := s.NextMessageAt(ctx, SMS); err != nil || !next.Equal(noon.Add(time.Minute)) {
			t.Fatal(next, err)
		}
		m, err = s.ClaimMessage(ctx, SMS, noon.Add(time.Minute))
		if must(t, err); m.Tries != 1 {
			t.Fatal(m)
		}
		must(t, s.SettleMessage(ctx, m, Attempt{State: Sent, Status: 200}, noon))

		// The server stopped while this one was on its way.
		_, err = s.ClaimMessage(ctx, Email, noon)
		must(t, err)
		must(t, s.GiveUpOnSending(ctx, "no_receipt"))
		_, err = s.ClaimMessage(ctx, Email, noon)
		wantNotFound(t, err)

		r, err := s.AlertResults(ctx, h.business, a.ID, true, 10)
		if err != nil || len(r) != 1 || r[0].Payment.Ref != "EXP1" || len(r[0].Messages) != 2 {
			t.Fatal(r, err)
		}
		for _, m := range r[0].Messages {
			if m.Kind == SMS && m.State != Sent || m.Kind == Email && (m.State != Unsure || m.Problem != "no_receipt") {
				t.Fatal(m)
			}
		}
		if a, err = s.Alert(ctx, h.business, a.ID); err != nil || a.Last.State != Unsure {
			t.Fatal("the worst of them is shown", a.Last, err)
		}
		var kept int
		must(t, s.queryRow(ctx, `SELECT COUNT(*) FROM alert_messages WHERE text <> '' OR address <> ''`).Scan(&kept))
		if kept != 0 {
			t.Fatal("texts and addresses stay after they were sent")
		}
		if r, err := s.Recipient(ctx, h.business, sms.ID); err != nil || r.Tested.IsZero() {
			t.Fatal(r, err)
		}
		must(t, s.DeleteAlertMessages(ctx, noon))
		if count(t, s, "alert_messages") != 2 {
			t.Fatal("deleted too early")
		}
		must(t, s.DeleteAlertMessages(ctx, noon.Add(time.Second)))
		if count(t, s, "alert_messages") != 0 {
			t.Fatal("kept too long")
		}
	})
}

func TestLimitAndLateness(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s, ctx := open(t, o), t.Context()
		h := newShop(t, s)
		sms := addRecipient(t, s, h, SMS, "+254700000001")
		a := addAlert(t, s, h, sms) // 3 a day
		for _, ref := range []string{"EXP1", "EXP2", "EXP3", "EXP4", "EXP5"} {
			record(t, s, h, pay(ref))
			queue(t, s, a, sms)
		}
		for i := range 4 {
			m, err := s.ClaimMessage(ctx, SMS, noon)
			must(t, err)
			state := Sent
			if i == 0 {
				state = Failed // does not count
			}
			must(t, s.SettleMessage(ctx, m, Attempt{State: state}, noon))
		}
		_, err := s.ClaimMessage(ctx, SMS, noon)
		wantNotFound(t, err)
		if a, err = s.Alert(ctx, h.business, a.ID); err != nil || a.Last.State != Failed {
			t.Fatal(a.Last, err)
		}
		var over int
		must(t, s.queryRow(ctx, `SELECT COUNT(*) FROM alert_messages WHERE problem = ?`, ProblemAlertLimit).Scan(&over))
		if over != 1 {
			t.Fatal(over)
		}
		record(t, s, h, pay("EXP6"))
		queue(t, s, a, sms)
		_, err = s.ClaimMessage(ctx, SMS, noon.Add(TooLate))
		wantNotFound(t, err)
		must(t, s.queryRow(ctx, `SELECT COUNT(*) FROM alert_messages WHERE problem = ?`, ProblemLate).Scan(&over))
		if over != 1 {
			t.Fatal("sent late")
		}
	})
}

func TestTurningAlertsOffDropsWhatWaits(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s, ctx := open(t, o), t.Context()
		h := newShop(t, s)
		sms := addRecipient(t, s, h, SMS, "+254700000001")
		for name, stop := range map[string]func(a Alert) error{
			"turned off": func(a Alert) error { return s.PauseAlert(ctx, h.business, a.ID) },
			"changed":    func(a Alert) error { return s.ChangeAlert(ctx, h.business, a) },
			"removed":    func(a Alert) error { return s.RemoveAlert(ctx, h.business, a.ID) },
			"nobody":     func(a Alert) error { return s.RemoveRecipient(ctx, h.business, sms.ID) },
		} {
			if _, err := s.Recipient(ctx, h.business, sms.ID); err != nil {
				sms = addRecipient(t, s, h, SMS, "+254700000001")
			}
			a := addAlert(t, s, h, sms)
			record(t, s, h, pay("A"+name))
			queue(t, s, a, sms)
			record(t, s, h, pay("B"+name))
			queue(t, s, a, sms)
			m, err := s.ClaimMessage(ctx, SMS, noon)
			must(t, err)
			must(t, stop(a))
			if _, err := s.ClaimMessage(ctx, SMS, noon); !errors.Is(err, ErrNotFound) {
				t.Fatal(name, "still sends", err)
			}
			// The one on its way may not be tried again, except by an alert that is still on.
			must(t, s.SettleMessage(ctx, m, Attempt{State: Waiting, NextAt: noon}, noon))
			if _, err := s.ClaimMessage(ctx, SMS, noon); (err == nil) != (name == "changed") {
				t.Fatal(name, err)
			}
			must(t, s.GiveUpOnSending(ctx, "x"))
			if name == "removed" {
				continue
			}
			if name == "nobody" {
				if a, err = s.Alert(ctx, h.business, a.ID); err != nil || a.Paused != PausedNobody || len(a.Actions) != 0 {
					t.Fatal(a, err)
				}
				if err := s.StartAlert(ctx, h.business, a.ID, noon); !errors.Is(err, ErrNobody) {
					t.Fatal(err)
				}
			}
			must(t, s.RemoveAlert(ctx, h.business, a.ID))
		}
	})
}

func TestTheSameRecipientTwice(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		mine, theirs := newShop(t, s), newShop(t, s)
		addRecipient(t, s, mine, Email, "a@example.com")
		addRecipient(t, s, theirs, Email, "a@example.com")
		if _, err := s.AddRecipients(t.Context(), mine.business, Recipient{Kind: Email, Name: "x", Address: "a@example.com"}); !errors.Is(err, ErrExists) {
			t.Fatal(err)
		}
	})
}

// A copy beside the real server must not send anything by itself.
func TestRestoredAlertsAreOff(t *testing.T) {
	o := options(t)
	s := open(t, o)
	h := newShop(t, s)
	sms := addRecipient(t, s, h, SMS, "+254700000001")
	a := addAlert(t, s, h, sms)
	record(t, s, h, pay("EXP1"))
	queue(t, s, a, sms)
	record(t, s, h, pay("EXP2"))
	b, err := s.Backup(t.Context(), noon)
	must(t, err)
	must(t, s.Close())
	_, err = Restore(t.Context(), o, RestoreOptions{From: b.Name}, noon)
	must(t, err)
	s = open(t, o)
	if a, err = s.Alert(t.Context(), h.business, a.ID); err != nil || a.Paused != PausedRestored || len(a.Actions) != 1 {
		t.Fatal(a, err)
	}
	_, err = s.NextNote(t.Context())
	wantNotFound(t, err)
	_, err = s.ClaimMessage(t.Context(), SMS, noon)
	wantNotFound(t, err)
	must(t, s.StartAlert(t.Context(), h.business, a.ID, noon))
	if a, err = s.Alert(t.Context(), h.business, a.ID); err != nil || a.Paused != "" {
		t.Fatal(a, err)
	}
}
