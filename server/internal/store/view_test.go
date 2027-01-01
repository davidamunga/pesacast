package store

import (
	"slices"
	"testing"
	"time"
)

// give lets someone who is not an owner see a business, or only some of its numbers.
func give(t *testing.T, s *Store, role string, business BusinessID, numbers ...string) Person {
	t.Helper()
	p := Person{ID: newID("per"), Name: "Sam", Role: role}
	must(t, s.write(t.Context(), func(x tx) error {
		if err := x.exec(`INSERT INTO people (id, name, email, password_hash, role, created_at) VALUES (?, ?, ?, '', ?, 1)`, p.ID, p.Name, p.ID, role); err != nil {
			return err
		}
		if err := x.exec(`INSERT INTO person_businesses (person_id, business_id, every_number) VALUES (?, ?, ?)`, p.ID, business, len(numbers) == 0); err != nil {
			return err
		}
		for _, n := range numbers {
			if err := x.exec(`INSERT INTO person_numbers (person_id, business_id, number_id) VALUES (?, ?, ?)`, p.ID, business, n); err != nil {
				return err
			}
		}
		return nil
	}))
	return p
}

func TestAViewIsWhatWasGiven(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h, other := newShop(t, s), newShop(t, s)
		second, err := s.AddNumber(t.Context(), h.business, "Second", "2")
		must(t, err)
		sender, err := s.AddSender(t.Context(), h.business, second.ID)
		must(t, err)
		record(t, s, h, pay("EXP1"))
		record(t, s, shop{business: h.business, number: second.ID, sender: sender}, pay("EXP2"))
		record(t, s, other, pay("EXP3"))
		period := Period{Start: noon.Add(-time.Hour), Step: time.Hour, Steps: 2, Back: 24 * time.Hour}

		check := func(p Person, want string, numbers int) {
			t.Helper()
			v, err := s.Reach(t.Context(), h.business, p)
			must(t, err)
			if p.Role != Owner && (v.MoneyOut || v.Balances || v.Fees) {
				t.Fatal("the role decides that", v)
			}
			all, err := s.Payments(t.Context(), h.business, v, Filter{}, 10)
			if got := refs(t, all, err); got != want {
				t.Fatalf("%q, not %q", got, want)
			}
			sum := int64(len(all)) * 50_000
			if d, err := s.Totals(t.Context(), h.business, v.Access, "", period, noon); err != nil || d.Sums[1] != sum || len(d.Numbers) != len(all) {
				t.Fatal(d, err)
			}
			list, err := s.Overviews(t.Context(), p, noon)
			// Both can be from the same millisecond, and then either can be first.
			i := slices.IndexFunc(list, func(o Overview) bool { return o.ID == h.business })
			if err != nil || i < 0 || list[i].Received != sum || list[i].Numbers != numbers || (len(list) == 1) != (p.Role != Owner) {
				t.Fatal(list, err)
			}
		}
		check(Person{Role: Owner}, "EXP2 EXP1", 2)
		check(give(t, s, Finance, h.business), "EXP2 EXP1", 2)
		some := give(t, s, Finance, h.business, h.number)
		check(some, "EXP1", 1)

		// What a removed number received is still theirs to see.
		must(t, s.RemoveNumber(t.Context(), h.business, h.number))
		check(some, "EXP1", 0)

		// Someone with no business, and a view that nobody filled in, see nothing.
		if list, err := s.Overviews(t.Context(), Person{ID: "per_none", Role: Viewer}, noon); err != nil || len(list) != 0 {
			t.Fatal(list, err)
		}
		if p, err := s.Payments(t.Context(), h.business, View{}, Filter{}, 10); err != nil || len(p) != 0 {
			t.Fatal(p, err)
		}
	})
}
