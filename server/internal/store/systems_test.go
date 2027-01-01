package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

var everything = Access{EveryNumber: true, MoneyOut: true, Balances: true}

const hook = "https://shop.example/hook"

func addKey(t *testing.T, s *Store, h shop, a Access) (id, token string) {
	t.Helper()
	id, token, err := s.AddKey(t.Context(), h.business, "Books", a)
	must(t, err)
	return id, token
}

func addWebhook(t *testing.T, s *Store, h shop, a Access) string {
	t.Helper()
	id, _, err := s.AddWebhook(t.Context(), h.business, "Shop", hook, a)
	must(t, err)
	return id
}

func sent(ref string) Payment {
	p := pay(ref)
	p.Direction = "sent"
	return p
}

// queued takes everything out of a webhook's queue, in order.
func queued(t *testing.T, s *Store, h shop, id string) (refs []string) {
	t.Helper()
	w, err := s.Webhook(t.Context(), h.business, id)
	must(t, err)
	for {
		o, err := s.NextOutgoing(t.Context(), h.business, id)
		if errors.Is(err, ErrNotFound) {
			return refs
		}
		must(t, err)
		refs = append(refs, o.Ref)
		must(t, s.Settle(t.Context(), h.business, w, o.ID, Outcome{At: noon, State: Delivered, Status: 200}))
	}
}

func same(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatal(got, "not", want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatal(got, "not", want)
		}
	}
}

func TestAKeySeesOnlyWhatItMay(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		second := h
		n, err := s.AddNumber(t.Context(), h.business, "Second", "1")
		must(t, err)
		second.number = n.ID
		second.sender, err = s.AddSender(t.Context(), h.business, n.ID)
		must(t, err)
		record(t, s, h, pay("A1"), sent("A2"))
		record(t, s, second, pay("B1"))

		sees := func(a Access, q Query) (refs []string) {
			t.Helper()
			_, token := addKey(t, s, h, a)
			b, k, err := s.KeyByToken(t.Context(), token, noon)
			if err != nil || b != h.business || k.End != token[len(token)-4:] {
				t.Fatal(b, k, err)
			}
			all, err := s.PaymentsFor(t.Context(), b, k.Access, q, 10)
			must(t, err)
			for _, p := range all {
				refs = append(refs, p.Ref)
				if (p.Balance != nil) != a.Balances {
					t.Fatal("wrong about the balance")
				}
			}
			return refs
		}
		same(t, sees(everything, Query{}), "A1", "A2", "B1")
		same(t, sees(Access{EveryNumber: true}, Query{}), "A1", "B1")
		same(t, sees(Access{Numbers: []string{second.number}}, Query{}), "B1")
		same(t, sees(Access{Numbers: []string{h.number}, MoneyOut: true}, Query{Newest: true}), "A2", "A1")
		same(t, sees(Access{}, Query{}))
		same(t, sees(everything, Query{After: 1}), "A2", "B1")
		same(t, sees(everything, Query{Before: 3, Newest: true}), "A2", "A1")
		same(t, sees(everything, Query{Ref: "A2"}), "A2")
		same(t, sees(everything, Query{Direction: "sent"}), "A2")
		same(t, sees(everything, Query{NumberID: second.number}), "B1")
		same(t, sees(everything, Query{From: noon, To: noon.Add(time.Millisecond)}), "A1", "A2", "B1")
		same(t, sees(everything, Query{To: noon}))

		hidden := all(t, s, h.business)[1]
		_, err = s.PaymentFor(t.Context(), h.business, Access{EveryNumber: true}, hidden.ID)
		wantNotFound(t, err)
		if p, err := s.PaymentFor(t.Context(), h.business, Access{EveryNumber: true, MoneyOut: true}, hidden.ID); err != nil || p.Balance != nil {
			t.Fatal(p, err)
		}
	})
}

func TestARemovedKeyStops(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		id, token := addKey(t, s, h, Access{Numbers: []string{h.number}})
		_, _, err := s.KeyByToken(t.Context(), token, noon)
		must(t, err)
		_, _, err = s.KeyByToken(t.Context(), token, noon.Add(time.Minute))
		must(t, err)
		keys, err := s.Keys(t.Context(), h.business)
		if err != nil || len(keys) != 1 || !keys[0].Used.Equal(noon) || len(keys[0].Numbers) != 1 {
			t.Fatal(keys, err)
		}
		wantNotFound(t, s.RemoveWebhook(t.Context(), h.business, id))
		must(t, s.RemoveKey(t.Context(), h.business, id))
		_, _, err = s.KeyByToken(t.Context(), token, noon)
		wantNotFound(t, err)
	})
}

func TestAWebhookGetsEachPaymentOnceInOrder(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		record(t, s, h, pay("OLD"))
		every, in := addWebhook(t, s, h, everything), addWebhook(t, s, h, Access{EveryNumber: true})
		none := addWebhook(t, s, h, Access{MoneyOut: true})
		record(t, s, h, pay("A1"), sent("A2"))
		record(t, s, h, pay("A1"), pay("OLD"), pay("A3"))
		same(t, queued(t, s, h, every), "A1", "A2", "A3")
		same(t, queued(t, s, h, in), "A1", "A3")
		same(t, queued(t, s, h, none))
		record(t, s, h, pay("A1"))
		same(t, queued(t, s, h, every))

		a1 := all(t, s, h.business)[1]
		must(t, s.SendAgain(t.Context(), h.business, every, a1.ID))
		same(t, queued(t, s, h, every), "A1")
		wantNotFound(t, s.SendAgain(t.Context(), h.business, every, all(t, s, h.business)[0].ID))
	})
}

func TestAWebhookStartsStopsAndFails(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		id := addWebhook(t, s, h, everything)
		_, err := s.Record(t.Context(), h.business, Event{SenderID: h.sender.ID, Source: "desktop", Device: "abc", At: noon, Payments: []Payment{pay("A1"), pay("A2")}})
		must(t, err)
		get := func() Webhook {
			t.Helper()
			w, err := s.Webhook(t.Context(), h.business, id)
			must(t, err)
			return w
		}
		due := func(want int) {
			t.Helper()
			if d, err := s.DueWebhooks(t.Context()); err != nil || len(d) != want {
				t.Fatal(d, err)
			}
		}
		if w := get(); w.Paused != PausedNew || w.Waiting != 2 {
			t.Fatal(w)
		}
		due(0)
		wantNotFound(t, s.StartWebhook(t.Context(), h.business, id, "https://another"))
		must(t, s.StartWebhook(t.Context(), h.business, id, hook))
		due(1)

		next, err := s.NextOutgoing(t.Context(), h.business, id)
		must(t, err)
		if next.Ref != "A1" || next.Source != "desktop" || next.Device != "abc" || next.NumberPhone != "0700000000" {
			t.Fatal(next)
		}
		fail := Outcome{At: noon, State: Waiting, Status: 500, Problem: "status", NextAt: noon.Add(5 * time.Second)}
		must(t, s.Settle(t.Context(), h.business, get(), next.ID, fail))
		fail.At = noon.Add(time.Minute)
		must(t, s.Settle(t.Context(), h.business, get(), next.ID, fail))
		if w := get(); w.Tries != 2 || !w.FailingSince.Equal(noon) || w.Status != 500 || !w.NextAt.Equal(noon.Add(5*time.Second)) {
			t.Fatal(w)
		}
		fail.Pause = PausedGaveUp
		must(t, s.Settle(t.Context(), h.business, get(), next.ID, fail))
		due(0)
		must(t, s.PauseWebhook(t.Context(), h.business, id))
		if w := get(); w.Paused != PausedGaveUp || w.Waiting != 2 {
			t.Fatal(w)
		}

		must(t, s.StartWebhook(t.Context(), h.business, id, hook))
		must(t, s.Settle(t.Context(), h.business, get(), next.ID, Outcome{At: noon, State: Failed, Status: 422, Problem: "status"}))
		if w := get(); w.Failed != 1 || w.Waiting != 1 || w.Tries != 0 || w.Problem != "" {
			t.Fatal(w)
		}
		d, err := s.Deliveries(t.Context(), h.business, id, false, 10)
		if err != nil || len(d) != 2 || d[1].State != Failed || d[1].Status != 422 || d[1].Tries != 4 || d[0].State != Waiting {
			t.Fatal(d, err)
		}
		if d, err := s.Deliveries(t.Context(), h.business, id, true, 10); err != nil || len(d) != 1 {
			t.Fatal(d, err)
		}
		must(t, s.SendAgain(t.Context(), h.business, id, ""))
		same(t, queued(t, s, h, id), "A1", "A2")

		must(t, s.PauseWebhook(t.Context(), h.business, id))
		if w := get(); w.Paused != PausedPerson {
			t.Fatal(w)
		}
	})
}

func TestChangingAWebhook(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		id := addWebhook(t, s, h, everything)
		must(t, s.StartWebhook(t.Context(), h.business, id, hook))
		record(t, s, h, pay("A1"), sent("A2"))
		old, err := s.Target(t.Context(), h.business, id)
		must(t, err)

		must(t, s.ChangeWebhook(t.Context(), h.business, id, "Renamed", hook, Access{Numbers: []string{h.number}}))
		w, err := s.Webhook(t.Context(), h.business, id)
		if err != nil || w.Paused != "" || w.Name != "Renamed" || w.Waiting != 1 || len(w.Numbers) != 1 {
			t.Fatal(w, err)
		}
		must(t, s.ChangeWebhook(t.Context(), h.business, id, "Renamed", "https://new.example", Access{}))
		w, err = s.Webhook(t.Context(), h.business, id)
		if err != nil || w.Paused != PausedNew || w.Waiting != 0 {
			t.Fatal(w, err)
		}

		must(t, s.StartWebhook(t.Context(), h.business, id, "https://new.example"))
		secret, err := s.NewWebhookSecret(t.Context(), h.business, id)
		must(t, err)
		now, err := s.Target(t.Context(), h.business, id)
		if err != nil || now.Secret != secret || secret == old.Secret || now.Paused != PausedNew || now.Business.ID != h.business {
			t.Fatal(now, err)
		}
		must(t, s.RemoveWebhook(t.Context(), h.business, id))
		_, err = s.Webhook(t.Context(), h.business, id)
		wantNotFound(t, err)
		record(t, s, h, pay("A3"))
	})
}

// Nobody can choose a removed number again, so an edit of something else must not drop its payments.
func TestARemovedNumbersPaymentsStayInTheQueue(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		n, err := s.AddNumber(t.Context(), h.business, "Second", "1")
		must(t, err)
		id := addWebhook(t, s, h, Access{Numbers: []string{h.number, n.ID}})
		record(t, s, h, pay("A1"))
		must(t, s.RemoveNumber(t.Context(), h.business, h.number))
		for range 2 {
			must(t, s.ChangeWebhook(t.Context(), h.business, id, "Renamed", hook, Access{Numbers: []string{n.ID}}))
		}
		same(t, queued(t, s, h, id), "A1")

		must(t, s.ChangeWebhook(t.Context(), h.business, id, "Renamed", hook, Access{EveryNumber: true}))
		must(t, s.ChangeWebhook(t.Context(), h.business, id, "Renamed", hook, Access{Numbers: []string{n.ID}}))
		if w, err := s.Webhook(t.Context(), h.business, id); err != nil || len(w.Numbers) != 1 {
			t.Fatal(w, err)
		}
	})
}

func TestNothingIsSentAgainThatAWebhookMayNoLongerHave(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		n, err := s.AddNumber(t.Context(), h.business, "Second", "1")
		must(t, err)
		id := addWebhook(t, s, h, everything)
		record(t, s, h, pay("A1"), sent("A2"))
		same(t, queued(t, s, h, id), "A1", "A2")
		p := all(t, s, h.business)
		must(t, s.ChangeWebhook(t.Context(), h.business, id, "Shop", hook, Access{EveryNumber: true}))
		must(t, s.SendAgain(t.Context(), h.business, id, p[0].ID))
		wantNotFound(t, s.SendAgain(t.Context(), h.business, id, p[1].ID))
		must(t, s.ChangeWebhook(t.Context(), h.business, id, "Shop", hook, Access{Numbers: []string{n.ID}, MoneyOut: true}))
		wantNotFound(t, s.SendAgain(t.Context(), h.business, id, p[0].ID))
	})
}

// A script that has read further than the backup goes must still get everything that comes after.
func TestARestoreSkipsNothingAndForgetsKeys(t *testing.T) {
	o := options(t)
	s := open(t, o)
	h := newShop(t, s)
	_, token := addKey(t, s, h, Access{Numbers: []string{h.number}})
	record(t, s, h, pay("A1"))
	b, err := s.Backup(t.Context(), noon)
	must(t, err)
	record(t, s, h, pay("A2"), pay("A3"))
	read, err := s.LastSeq(t.Context(), h.business)
	must(t, err)
	for i, at := range []time.Time{noon, noon.Add(time.Hour)} { // the same backup, twice
		must(t, s.Close())
		done, err := Restore(t.Context(), o, RestoreOptions{From: b.Name}, at)
		if err != nil || !done.KeysRemoved {
			t.Fatal(done, err)
		}
		s = open(t, o)
		_, _, err = s.KeyByToken(t.Context(), token, noon)
		wantNotFound(t, err)
		ref := []string{"B1", "C1"}[i]
		record(t, s, h, pay(ref))
		got, err := s.PaymentsFor(t.Context(), h.business, everything, Query{After: read}, 10)
		if err != nil || len(got) != 1 || got[0].Ref != ref {
			t.Fatal(got, err)
		}
		read = got[0].Seq
	}
}

// A copy beside the real server must not send everything a second time.
func TestARestoredWebhookWaits(t *testing.T) {
	for _, lost := range []bool{false, true} {
		o := options(t)
		s := open(t, o)
		h := newShop(t, s)
		id := addWebhook(t, s, h, everything)
		must(t, s.StartWebhook(t.Context(), h.business, id, hook))
		b, err := s.Backup(t.Context(), noon)
		must(t, err)
		must(t, s.Close())
		_, err = Restore(t.Context(), o, RestoreOptions{From: b.Name, NewKey: lost}, noon)
		must(t, err)
		s = open(t, o)
		if w, err := s.Webhook(t.Context(), h.business, id); err != nil || w.Paused != PausedRestored || w.HasSecret == lost {
			t.Fatal(w, err)
		}
		if _, err := s.Target(t.Context(), h.business, id); errors.Is(err, ErrNoSecret) != lost {
			t.Fatal(err)
		}
	}
}

func TestAnUpdateMakesABackupFirst(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		newShop(t, s)
		must(t, s.write(t.Context(), func(x tx) error {
			return errors.Join(x.exec(`DROP TABLE alert_messages`), x.exec(`DROP TABLE alert_notes`), x.exec(`DROP TABLE alert_actions`), x.exec(`DROP TABLE alerts`), x.exec(`DROP TABLE recipients`), x.exec(`DROP TABLE providers`), x.exec(`DROP TABLE messages_sent`), x.exec(`ALTER TABLE businesses DROP COLUMN sms_sender`), x.exec(`ALTER TABLE senders DROP COLUMN checked_in_at`), x.exec(`ALTER TABLE senders DROP COLUMN battery`), x.exec(`ALTER TABLE senders DROP COLUMN charging`), x.exec(`ALTER TABLE senders DROP COLUMN reads_messages`), x.exec(`ALTER TABLE senders DROP COLUMN unsent`), x.exec(`ALTER TABLE senders DROP COLUMN app_version`), x.exec(`DROP TABLE connect_codes`), x.exec(`DROP TABLE two_step`), x.exec(`DROP TABLE recovery_codes`), x.exec(`DROP TABLE passkeys`), x.exec(`DROP TABLE invites`), x.exec(`ALTER TABLE sessions DROP COLUMN second`), x.exec(`ALTER TABLE sessions DROP COLUMN ends_at`), x.exec(`ALTER TABLE links DROP COLUMN made_by`), x.exec(`ALTER TABLE senders DROP COLUMN added_by`), x.exec(`DROP TABLE person_numbers`), x.exec(`DROP TABLE person_businesses`), x.exec(`DROP TABLE activity`), x.exec(`ALTER TABLE payments DROP COLUMN account`), x.exec(`ALTER TABLE subscribers DROP COLUMN account`), x.exec(`DELETE FROM goose_db_version WHERE version_id >= 6`))
		}))
		must(t, s.Close())
		s = open(t, o)
		all, err := s.Backups()
		if err != nil || len(all) != 1 || s.BackupProblem() != nil {
			t.Fatal(all, err, s.BackupProblem())
		}
		if b, err := s.Businesses(t.Context()); err != nil || len(b) != 1 {
			t.Fatal(b, err)
		}
		must(t, s.Close())
		open(t, o)
		if files, _ := filepath.Glob(filepath.Join(o.DataDir, backupsFolder, "*")); len(files) != 1 {
			t.Fatal(files)
		}
	})
}

func TestAWebhookOrKeyCanBeForOneAccount(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		till, mpesa := everything, everything
		till.Account, mpesa.Account = "till", "mpesa"
		both, one, other := addWebhook(t, s, h, everything), addWebhook(t, s, h, till), addWebhook(t, s, h, mpesa)
		record(t, s, h, pay("M"), inTill(pay("T"), "received"), inTill(pay("S"), "settlement_in"), inTill(pay("S"), "settlement_out"))
		same(t, queued(t, s, h, both), "M", "T", "S", "S")
		same(t, queued(t, s, h, one), "T", "S", "S")
		same(t, queued(t, s, h, other), "M")
		wantNotFound(t, s.SendAgain(t.Context(), h.business, one, all(t, s, h.business)[0].ID))

		_, token := addKey(t, s, h, till)
		_, k, err := s.KeyByToken(t.Context(), token, noon)
		must(t, err)
		if p, err := s.PaymentsFor(t.Context(), h.business, k.Access, Query{Direction: "received"}, 10); err != nil || len(p) != 1 || p[0].Ref != "T" || p[0].Account != "till" {
			t.Fatal(p, err)
		}

		// What it may no longer have leaves the queue.
		record(t, s, h, pay("M2"), inTill(pay("T2"), "received"))
		must(t, s.ChangeWebhook(t.Context(), h.business, both, "Shop", hook, till))
		same(t, queued(t, s, h, both), "T2")
		if w, err := s.Webhook(t.Context(), h.business, both); err != nil || w.Account != "till" {
			t.Fatal(w, err)
		}
	})
}
