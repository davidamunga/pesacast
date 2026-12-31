package store

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func setUp(t *testing.T, s *Store) (p Person, session string) {
	t.Helper()
	code, err := s.NewSetupLink(t.Context(), noon)
	must(t, err)
	p, session, err = s.SetUp(t.Context(), code, Person{Name: "Jane", Email: "jane@example.com"}, "hash 1", "Chrome on Mac", noon)
	must(t, err)
	return p, session
}

func TestOnlyOnePersonCanSetUpTheServer(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		code, err := s.NewSetupLink(t.Context(), noon)
		must(t, err)
		var made atomic.Int32
		var all sync.WaitGroup
		for _, email := range []string{"a@x", "b@x", "c@x", "d@x", "e@x", "f@x"} {
			all.Go(func() {
				_, _, err := s.SetUp(t.Context(), code, Person{Name: "x", Email: email}, "hash", "Chrome on Mac", noon)
				if err == nil {
					made.Add(1)
				} else if !errors.Is(err, ErrAlreadySetUp) && !errors.Is(err, ErrLinkEnded) {
					t.Error(err)
				}
			})
		}
		all.Wait()
		if n := count(t, s, "people"); made.Load() != 1 || n != 1 || count(t, s, "sessions") != 1 || count(t, s, "links") != 0 {
			t.Fatal(made.Load(), n)
		}
		if ready, err := s.IsSetUp(t.Context()); !ready || err != nil {
			t.Fatal(ready, err)
		}
		if _, err := s.NewSetupLink(t.Context(), noon); !errors.Is(err, ErrAlreadySetUp) {
			t.Fatal(err)
		}
	})
}

func TestSessionsAndLinks(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		jane, first := setUp(t, s)
		p, hash, err := s.PersonByEmail(t.Context(), "jane@example.com")
		if err != nil || p != jane || hash != "hash 1" || p.Role != Owner {
			t.Fatal(p, hash, err)
		}
		if owners, err := s.Owners(t.Context()); err != nil || len(owners) != 1 || owners[0] != jane {
			t.Fatal(owners, err)
		}
		_, _, err = s.PersonByEmail(t.Context(), "nobody\x00@example.com")
		wantNotFound(t, err)
		if p, err := s.PersonBySession(t.Context(), first, noon.Add(2*time.Hour)); err != nil || p != jane {
			t.Fatal(p, err)
		}
		var used int64
		must(t, s.queryRow(t.Context(), `SELECT last_used_at FROM sessions`).Scan(&used))
		if used != noon.Add(2*time.Hour).UnixMilli() {
			t.Fatal("not kept going")
		}

		code, err := s.NewResetLink(t.Context(), jane.ID, noon)
		must(t, err)
		_, err = s.NewResetLink(t.Context(), "per_none", noon)
		wantNotFound(t, err)
		if p, _, err := s.CheckResetLink(t.Context(), code, noon); err != nil || p != jane {
			t.Fatal(p, err)
		}
		if _, _, err := s.CheckResetLink(t.Context(), code, noon.Add(LinkLasts)); !errors.Is(err, ErrLinkEnded) {
			t.Fatal(err)
		}
		p, second, err := s.ResetPassword(t.Context(), code, "hash 2", "Chrome on Mac", true, false, noon)
		if err != nil || p != jane {
			t.Fatal(p, err)
		}
		_, err = s.PersonBySession(t.Context(), first, noon)
		wantNotFound(t, err)
		// Someone whose old password was checked just before the change does not get in just after it.
		_, err = s.StartSession(t.Context(), jane.ID, "hash 1", "Chrome on Mac", false, false, noon)
		wantNotFound(t, err)
		third, err := s.StartSession(t.Context(), jane.ID, "hash 2", "Chrome on Mac", false, false, noon)
		must(t, err)

		must(t, s.EndSession(t.Context(), third))
		_, err = s.PersonBySession(t.Context(), third, noon)
		wantNotFound(t, err)
		_, err = s.PersonBySession(t.Context(), second, noon)
		must(t, err)

		must(t, s.DeleteEnded(t.Context(), noon.Add(time.Hour)))
		if count(t, s, "sessions") != 1 {
			t.Fatal("deleted a session that still works")
		}
		_, err = s.NewResetLink(t.Context(), jane.ID, noon)
		must(t, err)
		must(t, s.DeleteEnded(t.Context(), noon.Add(sessionUnused)))
		if count(t, s, "sessions")+count(t, s, "links") != 0 {
			t.Fatal("kept what no longer works")
		}
	})
}

func TestASharedDeviceIsSignedOut(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		jane, first := setUp(t, s)
		shared, err := s.StartSession(t.Context(), jane.ID, "hash 1", "Chrome on Windows", true, false, noon)
		must(t, err)
		before, ends := noon.Add(12*time.Hour-time.Second), noon.Add(12*time.Hour)
		// Using it does not make it last longer.
		_, err = s.PersonBySession(t.Context(), shared, before)
		must(t, err)
		if all, err := s.Sessions(t.Context(), jane.ID, first, before); err != nil || len(all) != 2 {
			t.Fatal(all, err)
		}
		must(t, s.DeleteEnded(t.Context(), before))
		if n := count(t, s, "sessions"); n != 2 {
			t.Fatal(n)
		}
		_, err = s.PersonBySession(t.Context(), shared, ends)
		wantNotFound(t, err)
		if all, err := s.Sessions(t.Context(), jane.ID, first, ends); err != nil || len(all) != 1 {
			t.Fatal(all, err)
		}
		must(t, s.DeleteEnded(t.Context(), ends))
		if n := count(t, s, "sessions"); n != 1 {
			t.Fatal(n)
		}
		_, err = s.PersonBySession(t.Context(), first, ends)
		must(t, err)
	})
}

func TestNoCodeOrTokenIsReadableInTheDatabase(t *testing.T) {
	s := open(t, options(t))
	jane, session := setUp(t, s)
	code, err := s.NewResetLink(t.Context(), jane.ID, noon)
	must(t, err)
	var link, token string
	must(t, s.queryRow(t.Context(), `SELECT code_hash FROM links`).Scan(&link))
	must(t, s.queryRow(t.Context(), `SELECT token_hash FROM sessions`).Scan(&token))
	if link == code || token == session || link != hash(code) || token != hash(session) {
		t.Fatal(link, token)
	}
}

func TestABrowserMarkIsForOnePerson(t *testing.T) {
	s := open(t, options(t))
	if m := s.BrowserMark("per_1"); !s.IsBrowserMark("per_1", m) || s.IsBrowserMark("per_2", m) || s.IsBrowserMark("per_1", "") {
		t.Fatal(m)
	}
}

func TestALinkDoesOnlyWhatItWasMadeFor(t *testing.T) {
	s := open(t, options(t))
	setup, err := s.NewSetupLink(t.Context(), noon)
	must(t, err)
	if _, _, err := s.ResetPassword(t.Context(), setup, "hash", "Chrome on Mac", true, false, noon); !errors.Is(err, ErrLinkEnded) {
		t.Fatal(err)
	}
	if err := s.CheckSetupLink(t.Context(), setup, noon); err != nil {
		t.Fatal("used up by the wrong page:", err)
	}
	jane, _, err := s.SetUp(t.Context(), setup, Person{Name: "Jane", Email: "jane@example.com"}, "hash", "Chrome on Mac", noon)
	must(t, err)
	reset, err := s.NewResetLink(t.Context(), jane.ID, noon)
	must(t, err)
	if err := s.CheckSetupLink(t.Context(), reset, noon); !errors.Is(err, ErrLinkEnded) {
		t.Fatal(err)
	}

	// A command can make a setup link at the very moment that someone finishes setup with another.
	must(t, s.write(t.Context(), func(x tx) error { return x.addLink(setupLink, nil, "late", noon) }))
	if _, _, err := s.SetUp(t.Context(), "late", Person{Name: "Eve", Email: "eve@example.com"}, "hash", "Chrome on Mac", noon); !errors.Is(err, ErrAlreadySetUp) {
		t.Fatal("a second person set up the server:", err)
	}
}

func TestManagingYourAccount(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		ctx := t.Context()
		jane, here := setUp(t, s)
		there, err := s.StartSession(ctx, jane.ID, "hash 1", "Safari on iPhone", false, false, noon.Add(time.Hour))
		must(t, err)
		later := noon.Add(2 * time.Hour)
		all, err := s.Sessions(ctx, jane.ID, here, later)
		if err != nil || len(all) != 2 || !all[0].This || all[0].Device != "Chrome on Mac" || all[1].This || all[1].Device != "Safari on iPhone" || !all[1].Used.Equal(noon.Add(time.Hour)) {
			t.Fatal(all, err)
		}
		if old, err := s.Sessions(ctx, jane.ID, here, noon.Add(SessionLasts)); err != nil || len(old) != 0 {
			t.Fatal("ended ones are listed", old, err)
		}
		must(t, s.EndSessionByID(ctx, "per_other", all[1].ID))
		if _, err := s.PersonBySession(ctx, there, later); err != nil {
			t.Fatal("someone else ended it", err)
		}
		must(t, s.EndSessionByID(ctx, jane.ID, all[1].ID))
		_, err = s.PersonBySession(ctx, there, later)
		wantNotFound(t, err)

		must(t, s.RenamePerson(ctx, jane.ID, "Jane W"))
		wantNotFound(t, s.ChangeEmail(ctx, jane.ID, "hash 0", "new@example.com"))
		must(t, s.ChangeEmail(ctx, jane.ID, "hash 1", "new@example.com"))
		must(t, s.write(ctx, func(x tx) error {
			return x.exec(`INSERT INTO people (id, name, email, password_hash, role, created_at) VALUES ('per_2', 'Eve', 'eve@example.com', 'h', 'viewer', 1)`)
		}))
		if err := s.ChangeEmail(ctx, jane.ID, "hash 1", "eve@example.com"); !errors.Is(err, ErrTaken) {
			t.Fatal(err)
		}

		link, err := s.NewResetLink(ctx, jane.ID, noon)
		must(t, err)
		there, err = s.StartSession(ctx, jane.ID, "hash 1", "Safari on iPhone", false, false, noon)
		must(t, err)
		wantNotFound(t, s.ChangePassword(ctx, jane.ID, "hash 0", "hash 2", here))
		must(t, s.ChangePassword(ctx, jane.ID, "hash 1", "hash 2", here))
		if p, err := s.PersonBySession(ctx, here, later); err != nil || p.Name != "Jane W" || p.Email != "new@example.com" {
			t.Fatal(p, err)
		}
		_, err = s.PersonBySession(ctx, there, later)
		wantNotFound(t, err)
		if _, _, err := s.CheckResetLink(ctx, link, noon); !errors.Is(err, ErrLinkEnded) {
			t.Fatal("an old link still sets a password", err)
		}
	})
}
