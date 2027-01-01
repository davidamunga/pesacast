package store

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/davidamunga/pesacast/server/internal/payment"
)

func did(t *testing.T, s *Store) []Entry {
	t.Helper()
	all, err := s.Activity(t.Context(), "", 100)
	must(t, err)
	return all
}

func TestActivitySaysWhoDidWhat(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		jane, _ := setUp(t, s)
		if e := did(t, s); len(e) != 1 || e[0].Action != didSetUp || e[0].By.ID != jane.ID || e[0].By.Name != "Jane" || e[0].Detail != "Chrome on Mac" {
			t.Fatal(e)
		}
		h := newShop(t, s) // as a command would
		if e := did(t, s)[0]; e.By != (Person{}) {
			t.Fatal(e)
		}
		ctx := By(t.Context(), jane)
		must(t, s.RenameBusiness(ctx, h.business, "New name"))
		if e := did(t, s)[0]; e.Action != didRenameBusiness || e.By.ID != jane.ID || e.Business != (Business{h.business, "New name"}) || e.Item == "New name" || e.Detail != "New name" || e.Times != 1 {
			t.Fatal(e)
		}
		// What is gone still has its name.
		id, _, err := s.AddKey(ctx, h.business, "Online shop", everything)
		must(t, err)
		must(t, s.RemoveKey(ctx, h.business, id))
		if e := did(t, s)[0]; e.Action != didRemoveKey || e.Item != "Online shop" {
			t.Fatal(e)
		}

		var seen []string
		for before := ""; ; {
			page, err := s.Activity(t.Context(), before, 2)
			must(t, err)
			if len(page) == 0 {
				break
			}
			for _, e := range page {
				seen = append(seen, e.ID)
			}
			before = page[len(page)-1].ID
		}
		all := did(t, s)
		if len(seen) != len(all) {
			t.Fatal(len(seen), len(all))
		}
		for i, e := range all {
			if e.ID != seen[i] {
				t.Fatal("the pages differ from the whole list")
			}
		}
	})
}

func TestEntriesStayInOrderWithinAMillisecond(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		must(t, s.write(t.Context(), func(x tx) error {
			for i := range 50 {
				if err := x.noteServer(didChangeAddress, string(rune('A'+i))); err != nil {
					return err
				}
			}
			return nil
		}))
		for i, e := range did(t, s) {
			if e.Detail != string(rune('A'+49-i)) {
				t.Fatal(i, e.Detail)
			}
		}
	})
}

func TestAChangeAndItsEntryAreSavedTogether(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		jane, _ := setUp(t, s)
		h := newShop(t, s)
		before := len(did(t, s))

		// A change that fails leaves no entry, and one that changes nothing makes none.
		wantNotFound(t, s.ChangeNumber(t.Context(), h.business, "num_none", "x", "1"))
		wantNotFound(t, s.ChangePassword(t.Context(), jane.ID, "wrong", "hash 2", ""))
		must(t, s.RemoveLogo(t.Context(), h.business))
		must(t, s.EndSessionByID(t.Context(), jane.ID, "dev_none"))
		n, err := s.Number(t.Context(), h.business, h.number)
		must(t, err)
		must(t, s.ChangeNumber(t.Context(), h.business, n.ID, n.Name, n.Phone))
		must(t, s.RenamePerson(t.Context(), jane.ID, jane.Name))
		shop, err := s.Business(t.Context(), h.business)
		must(t, err)
		must(t, s.RenameBusiness(t.Context(), h.business, shop.Name))
		if n := len(did(t, s)); n != before {
			t.Fatal(n, before)
		}

		// An entry that cannot be written undoes its change.
		must(t, s.write(t.Context(), func(x tx) error { return x.exec(`ALTER TABLE activity RENAME TO elsewhere`) }))
		if err := s.RenameBusiness(t.Context(), h.business, "Unseen"); err == nil {
			t.Fatal("changed without an entry")
		}
		if _, err := s.AddNumber(t.Context(), h.business, "Unseen", "1"); err == nil {
			t.Fatal("added without an entry")
		}
		if b, err := s.Business(t.Context(), h.business); err != nil || b.Name == "Unseen" {
			t.Fatal(b, err)
		}
		if n, err := s.Numbers(t.Context(), h.business); err != nil || len(n) != 1 {
			t.Fatal(n, err)
		}
	})
}

func TestTheLogSaysWhatAKeyOrWebhookCanSee(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		second, err := s.AddNumber(t.Context(), h.business, "Second", "2")
		must(t, err)
		last := func(action, item, detail string, changes ...string) {
			t.Helper()
			if e := did(t, s)[0]; e.Action != action || e.Item != item || e.Detail != detail || !slices.Equal(e.Changes, changes) {
				t.Fatalf("%+v", e)
			}
		}
		little := Access{Numbers: []string{h.number}, Account: "till"}
		_, _, err = s.AddKey(t.Context(), h.business, "Script", little)
		must(t, err)
		last(didAddKey, "Script", "", someNumbers, tillOnly)
		id, _, err := s.AddWebhook(t.Context(), h.business, "Shop", hook, Access{EveryNumber: true, MoneyOut: true, Balances: true})
		must(t, err)
		last(didAddWebhook, "Shop", "", everyNumber, moneyOutOn, balancesOn)

		change := func(name, url string, a Access) {
			t.Helper()
			must(t, s.ChangeWebhook(t.Context(), h.business, id, name, url, a))
		}
		change("Shop", hook, little)
		last(didChangeWebhook, "Shop", "", someNumbers, tillOnly, moneyOutOff, balancesOff)
		before := len(did(t, s))
		change("Shop", hook, little)
		if len(did(t, s)) != before {
			t.Fatal("nothing was changed")
		}
		little.Numbers = []string{second.ID}
		change("Shop 2", hook, little)
		last(didChangeWebhook, "Shop", "Shop 2", otherNumbers, newName)
		change("Shop 2", hook+"/other", little)
		last(didRedirectWebhook, "Shop 2", "")
		little.Balances, little.Account = true, ""
		change("Shop 2", hook, little)
		last(didRedirectWebhook, "Shop 2", "", bothAccounts, balancesOn)

		must(t, s.ChangeNumber(t.Context(), h.business, second.ID, "Second", "3"))
		last(didChangeNumber, "Second", "", newPhone)
		must(t, s.ChangeNumber(t.Context(), h.business, second.ID, "Third", "4"))
		last(didChangeNumber, "Second", "Third", newName, newPhone)
	})
}

func TestGuessingDoesNotFillTheLog(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		jane, _ := setUp(t, s)
		for range 5 {
			must(t, s.WrongPassword(t.Context(), jane))
			must(t, s.WrongPassword(t.Context(), Person{}))
			must(t, s.WrongPassword(By(t.Context(), jane), jane))
		}
		all := did(t, s)
		if len(all) != 4 {
			t.Fatal(all)
		}
		for _, e := range all[:3] {
			if e.Times != 5 || e.Last.Before(e.At) || (e.Action == didFailToConfirm) != (e.By.ID != "") {
				t.Fatal(e)
			}
		}
		must(t, s.write(t.Context(), func(x tx) error {
			return x.exec(`UPDATE activity SET at = at - ?`, (time.Hour + time.Second).Milliseconds()) // exactly an hour still counts
		}))
		must(t, s.WrongPassword(t.Context(), jane))
		if all := did(t, s); len(all) != 5 || all[0].Times != 1 || all[0].Item != "Jane" {
			t.Fatal(all)
		}

		// Unknown emails have one entry for the whole day in Kenya, and it says when the last one was.
		y, m, d := time.Now().In(payment.Nairobi).Date()
		midnight := time.Date(y, m, d, 0, 0, 0, 0, payment.Nairobi)
		unknown := func() (out []Entry) {
			for _, e := range did(t, s) {
				if e.Action == didFailToSignIn && e.Item == "" {
					out = append(out, e)
				}
			}
			return out
		}
		move := func(to time.Time) {
			must(t, s.write(t.Context(), func(x tx) error {
				return x.exec(`UPDATE activity SET at = ?, last_at = ? WHERE action = ? AND item_id = ''`, to.UnixMilli(), to.UnixMilli(), didFailToSignIn)
			}))
		}
		move(midnight)
		must(t, s.WrongPassword(t.Context(), Person{}))
		if e := unknown(); len(e) != 1 || e[0].Times != 6 || !e[0].At.Equal(midnight) || !e[0].Last.After(midnight) {
			t.Fatal(e)
		}
		move(midnight.Add(-time.Millisecond))
		must(t, s.WrongPassword(t.Context(), Person{}))
		if e := unknown(); len(e) != 2 || e[0].Times != 1 {
			t.Fatal(e)
		}
	})
}

func TestARestoreIsInTheLogOfWhatItPutBack(t *testing.T) {
	o := options(t)
	s := open(t, o)
	setUp(t, s)
	b, err := s.Backup(t.Context(), noon)
	must(t, err)
	must(t, errors.Join(s.Downloaded(t.Context(), b.Name), s.Close()))
	_, err = Restore(t.Context(), o, RestoreOptions{From: b.Name}, noon)
	must(t, err)
	if all := did(t, open(t, o)); len(all) != 2 || all[0].Action != didRestore || all[1].Action != didSetUp {
		t.Fatal(all)
	}
}
