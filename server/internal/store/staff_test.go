package store

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func TestStaff(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		jane, _ := setUp(t, s)
		h, other := newShop(t, s), newShop(t, s)
		second, err := s.AddNumber(t.Context(), h.business, "Second", "2")
		must(t, err)
		asJane := By(t.Context(), jane)
		some := []Share{{Business: h.business, Numbers: []string{second.ID, h.number, h.number}}}
		join := func(name, role string, shares []Share) (Person, string) {
			t.Helper()
			_, code, _, err := s.Invite(asJane, name, role, shares, noon)
			must(t, err)
			p, session, err := s.Join(t.Context(), code, Person{Name: name, Email: name}, "hash", "Chrome on Mac", noon)
			must(t, err)
			return p, session
		}
		find := func(id string) Staff {
			t.Helper()
			all, err := s.People(t.Context(), noon)
			must(t, err)
			for _, p := range all {
				if p.ID == id {
					return p
				}
			}
			t.Fatal("no such person")
			return Staff{}
		}

		_, code, _, err := s.Invite(asJane, "Sam", Viewer, some, noon)
		must(t, err)
		if e := did(t, s)[0]; e.Action != didInvite || e.Item != "Sam" || e.By.ID != jane.ID || !slices.Equal(e.Changes, []string{"role_viewer", theirBusinesses, someNumbers}) || e.Detail == "" {
			t.Fatal(e)
		}
		// One of the numbers is removed before the link is used.
		must(t, s.RemoveNumber(t.Context(), h.business, second.ID))
		sam, session, err := s.Join(t.Context(), code, Person{Name: "Sam", Email: "sam"}, "hash", "Chrome on Mac", noon)
		must(t, err)
		if p, err := s.PersonBySession(t.Context(), session, noon); err != nil || p != sam || p.Role != Viewer {
			t.Fatal(p, err)
		}
		if p := find(sam.ID); len(p.Shares) != 1 || p.Shares[0].EveryNumber || !slices.Equal(p.Shares[0].Numbers, []string{h.number}) || p.Used.IsZero() {
			t.Fatal(p)
		}
		if p := find(jane.ID); len(p.Shares) != 0 {
			t.Fatal(p)
		}
		_, _, _, err = s.Invite(asJane, "x", Viewer, []Share{{Business: h.business, Numbers: []string{other.number}}}, noon)
		wantNotFound(t, err)

		// The same again changes nothing.
		before := len(did(t, s))
		same := []Share{{Business: h.business, Numbers: []string{h.number}}}
		must(t, s.ChangePerson(asJane, sam.ID, Viewer, same))
		if len(did(t, s)) != before {
			t.Fatal(did(t, s)[0])
		}
		// What a removed number received stays theirs, for as long as they have some of the business.
		third, err := s.AddNumber(t.Context(), h.business, "Third", "3")
		must(t, err)
		must(t, s.RemoveNumber(t.Context(), h.business, h.number))
		must(t, s.ChangePerson(asJane, sam.ID, Finance, []Share{{Business: h.business, Numbers: []string{third.ID}}, {Business: other.business, EveryNumber: true}}))
		sam.Role = Finance
		if v, err := s.Reach(t.Context(), h.business, sam); err != nil || !v.Allows(third.ID) || !v.Allows(h.number) {
			t.Fatal(v, err)
		}
		if v, err := s.Reach(t.Context(), other.business, sam); err != nil || !v.EveryNumber {
			t.Fatal(v, err)
		}
		// A change that is refused changes nothing.
		wantNotFound(t, s.ChangePerson(asJane, sam.ID, Viewer, []Share{{Business: other.business, EveryNumber: true}, {Business: "biz_none", EveryNumber: true}}))
		if p := find(sam.ID); p.Role != Finance || len(p.Shares) != 2 {
			t.Fatal(p)
		}

		// Links that an owner made end with them. Those of another owner go on.
		eve, _ := join("eve", Owner, some)
		if p := find(eve.ID); len(p.Shares) != 0 {
			t.Fatal("an owner sees everything", p)
		}
		asEve := By(t.Context(), eve)
		_, evesInvite, _, err := s.Invite(asEve, "x", Owner, nil, noon)
		must(t, err)
		_, janesInvite, _, err := s.Invite(asJane, "y", Owner, nil, noon)
		must(t, err)
		evesLink, err := s.NewResetLink(asEve, sam.ID, noon)
		must(t, err)
		must(t, s.ChangePerson(asJane, eve.ID, Viewer, []Share{{Business: other.business, EveryNumber: true}}))
		if _, err := s.CheckInvite(t.Context(), evesInvite, noon); !errors.Is(err, ErrLinkEnded) {
			t.Fatal(err)
		}
		if _, _, err := s.CheckResetLink(t.Context(), evesLink, noon); !errors.Is(err, ErrLinkEnded) {
			t.Fatal(err)
		}
		if _, err := s.CheckInvite(t.Context(), janesInvite, noon); err != nil {
			t.Fatal(err)
		}

		// Eve was still an owner when she asked.
		_, _, _, err = s.Invite(asEve, "x", Owner, nil, noon)
		_, reset := s.NewResetLink(asEve, jane.ID, noon)
		for _, err := range []error{err, reset, s.RemovePerson(asEve, jane.ID), s.ChangePerson(asEve, eve.ID, Owner, nil), s.SignOutPerson(asEve, jane.ID), s.RemoveInvite(asEve, "inv_none")} {
			if !errors.Is(err, ErrNotOwner) {
				t.Fatal(err)
			}
		}
		if err := s.RemovePerson(asJane, jane.ID); !errors.Is(err, ErrLastOwner) {
			t.Fatal(err)
		}
		if err := s.ChangePerson(asJane, jane.ID, Viewer, []Share{{Business: other.business, EveryNumber: true}}); !errors.Is(err, ErrLastOwner) {
			t.Fatal(err)
		}
		if p := find(jane.ID); p.Role != Owner {
			t.Fatal(p)
		}

		must(t, s.RemovePerson(asJane, sam.ID))
		_, err = s.PersonBySession(t.Context(), session, noon)
		wantNotFound(t, err)
		wantNotFound(t, s.RemovePerson(asJane, sam.ID))
		if e := did(t, s)[0]; e.Action != didRemovePerson || e.Item != "Sam" {
			t.Fatal(e)
		}
		must(t, s.DeleteEnded(t.Context(), noon.Add(25*time.Hour)))
		if count(t, s, "invites") != 0 {
			t.Fatal("kept an invite that ended")
		}
	})
}
