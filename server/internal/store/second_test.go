package store

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/davidamunga/pesacast/server/internal/auth"
)

func owner(t *testing.T, s *Store) Person {
	t.Helper()
	code, err := s.NewSetupLink(t.Context(), noon)
	must(t, err)
	p, _, err := s.SetUp(t.Context(), code, Person{Name: "Jane", Email: "jane@example.com"}, "hash", "Chrome on Mac", noon)
	must(t, err)
	return p
}

func TestACodeWorksOnceEvenManyAtATime(t *testing.T) {
	t.Parallel()
	s := open(t, options(t))
	p := owner(t, s)
	secret := auth.NewCodeSecret()
	codes, err := s.SetTwoStep(t.Context(), p.ID, "", secret, 0, noon)
	must(t, err)
	for _, typed := range []string{auth.CodeNow(secret, noon), codes[3]} {
		var worked atomic.Int32
		var wg sync.WaitGroup
		for range 20 {
			wg.Go(func() {
				ok, err := s.UseCode(t.Context(), p, typed, noon)
				if err != nil {
					t.Error(err)
				}
				if ok {
					worked.Add(1)
				}
			})
		}
		wg.Wait()
		if worked.Load() != 1 {
			t.Fatal(typed, worked.Load())
		}
	}
	v, err := s.Second(t.Context(), p.ID, "")
	if err != nil || !v.App || v.Codes != 9 || !v.Since.Equal(noon) {
		t.Fatal(v, err)
	}
}

func TestSecretsAreSealed(t *testing.T) {
	t.Parallel()
	s := open(t, options(t))
	p := owner(t, s)
	secret := auth.NewCodeSecret()
	codes, err := s.SetTwoStep(t.Context(), p.ID, "", secret, 0, noon)
	must(t, err)
	kept, err := list(t.Context(), s, func(r scanner) (v string, err error) { return v, r.Scan(&v) },
		`SELECT secret FROM two_step UNION ALL SELECT code FROM recovery_codes`)
	must(t, err)
	if len(kept) != 11 {
		t.Fatal(kept)
	}
	for _, private := range append(codes, secret) {
		if slices.ContainsFunc(kept, func(v string) bool { return strings.Contains(v, private) }) {
			t.Fatal("a secret is kept as it is")
		}
	}
	// Someone who can write to the database cannot give a person another's secret.
	must(t, s.write(t.Context(), func(tx tx) error {
		return errors.Join(tx.exec(`INSERT INTO people (id, name, email, password_hash, role, created_at) VALUES ('per_eve', 'Eve', 'eve@example.com', 'hash', 'viewer', 1)`),
			tx.exec(`INSERT INTO two_step (person_id, secret, last_step, since) SELECT 'per_eve', secret, 0, since FROM two_step`))
	}))
	if ok, err := s.UseCode(t.Context(), Person{ID: "per_eve"}, auth.CodeNow(secret, noon), noon); ok || err == nil {
		t.Fatal(ok, err)
	}
}

func TestSecondStepsLeaveWithThePerson(t *testing.T) {
	t.Parallel()
	s := open(t, options(t))
	jane := owner(t, s)
	ctx := By(t.Context(), jane)
	_, code, _, err := s.Invite(ctx, "Eve", Owner, nil, noon)
	must(t, err)
	eve, _, err := s.Join(t.Context(), code, Person{Name: "Eve", Email: "eve@example.com"}, "hash", "Chrome on Mac", noon)
	must(t, err)
	give := func() {
		_, err := s.SetTwoStep(t.Context(), eve.ID, "", auth.NewCodeSecret(), 0, noon)
		must(t, err)
		must(t, s.AddPasskey(t.Context(), Passkey{Person: eve.ID, Name: "Chrome", Domain: "a.example", Key: "k", Credential: "{}"}, "", noon))
	}
	give()
	must(t, s.ResetSecond(ctx, eve.ID))
	if v, err := s.Second(t.Context(), eve.ID, "a.example"); err != nil || v != (Second{}) {
		t.Fatal(v, err)
	}
	if err := s.ResetSecond(By(t.Context(), Person{ID: "per_no"}), eve.ID); !errors.Is(err, ErrNotOwner) {
		t.Fatal(err)
	}
	give() // the same passkey can be added again
	must(t, s.RemovePerson(ctx, eve.ID))
	for _, table := range []string{"two_step", "recovery_codes", "passkeys"} {
		var n int
		if must(t, s.queryRow(t.Context(), `SELECT count(*) FROM `+table).Scan(&n)); n != 0 {
			t.Fatal(table, n)
		}
	}
}

func TestATicketWorksOnlyForItsPurposeAndTime(t *testing.T) {
	t.Parallel()
	s := open(t, options(t))
	ticket := s.Ticket("one", "some text", noon.Add(time.Minute))
	if text, ok := s.OpenTicket("one", ticket, noon); !ok || text != "some text" {
		t.Fatal(text, ok)
	}
	for _, c := range []struct {
		purpose, ticket string
		at              time.Time
	}{{"two", ticket, noon}, {"one", ticket, noon.Add(time.Minute)}, {"one", "", noon}, {"one", ticket[:len(ticket)-2], noon}} {
		if _, ok := s.OpenTicket(c.purpose, c.ticket, c.at); ok {
			t.Fatal(c)
		}
	}
}

// A backup carries the codes. Without the key file they cannot be read, and must not lock anyone out.
func TestRestoringWithoutTheKeyTurnsTwoStepOff(t *testing.T) {
	t.Parallel()
	for name, lost := range map[string]bool{"with the key": false, "without it": true} {
		o := options(t)
		s := open(t, o)
		p := owner(t, s)
		secret := auth.NewCodeSecret()
		_, err := s.SetTwoStep(t.Context(), p.ID, "", secret, 0, noon)
		must(t, err)
		must(t, s.AddPasskey(t.Context(), Passkey{Person: p.ID, Name: "Chrome", Domain: "a.example", Key: "k", Credential: "{}"}, "", noon))
		b, err := s.Backup(t.Context(), threeAM(29))
		must(t, err)
		to := options(t)
		r := RestoreOptions{From: o.DataDir + "/backups/" + b.Name, KeyFile: o.KeyFile, NewKey: lost}
		_, err = Restore(t.Context(), to, r, noon)
		must(t, err)
		again := open(t, to)
		v, err := again.Second(t.Context(), p.ID, "a.example")
		if err != nil || v.App == lost || v.Passkeys != 1 {
			t.Fatal(name, v, err)
		}
		if ok, err := again.UseCode(t.Context(), p, auth.CodeNow(secret, noon), noon); err != nil || ok == lost {
			t.Fatal(name, ok, err)
		}
	}
}

func TestTheLastSecondStepStaysWhereOneIsNeeded(t *testing.T) {
	t.Parallel()
	s := open(t, options(t))
	p := owner(t, s)
	add := func(key, domain string) {
		must(t, s.AddPasskey(t.Context(), Passkey{Person: p.ID, Name: "Chrome", Domain: domain, Key: key, Credential: "{}"}, "", noon))
	}
	_, err := s.SetTwoStep(t.Context(), p.ID, "", auth.NewCodeSecret(), 0, noon)
	must(t, err)
	add("k1", "old.example")
	if err := s.TurnTwoStepOff(t.Context(), p.ID, true, "a.example"); !errors.Is(err, ErrStillNeeded) {
		t.Fatal(err)
	}
	add("k2", "a.example")
	must(t, s.TurnTwoStepOff(t.Context(), p.ID, true, "a.example"))
	all, err := s.Passkeys(t.Context(), p.ID)
	must(t, err)
	for _, k := range all {
		if err := s.RemovePasskey(t.Context(), p.ID, k.ID, true, "a.example"); errors.Is(err, ErrStillNeeded) != (k.Domain == "a.example") {
			t.Fatal(k.Domain, err)
		}
	}
	if v, err := s.Second(t.Context(), p.ID, "a.example"); err != nil || v.Passkeys != 1 {
		t.Fatal(v, err)
	}
}
