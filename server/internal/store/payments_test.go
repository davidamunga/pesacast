package store

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func refs(t *testing.T, p []StoredPayment, err error) string {
	t.Helper()
	must(t, err)
	var out []string
	for _, p := range p {
		out = append(out, p.Ref)
	}
	return strings.Join(out, " ")
}

func TestPaymentsAreListedNewestFirst(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		at := func(ref string, minutes int, direction string) Payment {
			p := pay(ref)
			p.Time, p.Direction = noon.Add(time.Duration(minutes)*time.Minute), direction
			return p
		}
		// D and E are in the same minute, and A arrives late.
		record(t, s, h, at("C", 3, "sent"), at("D", 4, "received"), at("E", 4, "received"), at("B", 2, "a new kind"), at("A", 1, "received"))
		for want, f := range map[string]Filter{
			"E D C B A": {},
			"E D A":     {In: true},
			"C B":       {Out: true},
			"C":         {Out: true, From: noon.Add(3 * time.Minute)},
			"B A":       {To: noon.Add(3 * time.Minute)},
			"":          {NumberID: "num_none"},
		} {
			p, err := s.Payments(t.Context(), h.business, FullView(), f, 10)
			if got := refs(t, p, err); got != want {
				t.Errorf("%+v: %q, not %q", f, got, want)
			}
		}
		// Page by page, nothing is skipped or shown twice.
		var seen []string
		f := Filter{}
		for {
			p, err := s.Payments(t.Context(), h.business, FullView(), f, 1)
			must(t, err)
			if len(p) == 0 {
				break
			}
			seen, f.Before = append(seen, p[0].Ref), p[0].ID
		}
		if !slices.Equal(seen, []string{"E", "D", "C", "B", "A"}) {
			t.Fatal(seen)
		}
		p, err := s.Payments(t.Context(), h.business, FullView(), Filter{}, 1)
		must(t, err)
		one, err := s.Payment(t.Context(), h.business, FullView(), p[0].ID)
		if err != nil || one.Ref != "E" || one.NumberName != "Till" || *one.Balance != 100_050 || !one.Time.Equal(noon.Add(4*time.Minute)) {
			t.Fatal(one, err)
		}
	})
}

func TestSearch(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		a, b, c := pay("TLT8J7R2WE"), pay("TLT8K2M4QA"), pay("TLT8H9C3VK")
		a.Party, a.Amount = "Mwangaza  Wholesalers 100%", 320_000
		b.Party, b.Amount = "ÉMILE_ACHIENG", 120_050
		c.Party, c.Amount = "1200 Shop!", 100
		record(t, s, h, a, b, c)
		for text, want := range map[string]string{
			"tlt8j7r2we":             a.Ref,
			" TLT8J7R2WE ":           a.Ref,
			"wholesalers mwangaza":   a.Ref,
			"mwangaza wholesalers ":  a.Ref,
			"émile":                  b.Ref,
			"3200":                   a.Ref,
			"KES 3,200":              a.Ref,
			"ksh 3,200.00":           a.Ref,
			"1,200.50":               b.Ref,
			"1200":                   c.Ref,
			"%":                      a.Ref,
			"_":                      b.Ref,
			"!":                      c.Ref,
			"'":                      "",
			"mwangaza achieng":       "",
			"nan":                    "",
			"1e3":                    "",
			"":                       "",
			"   ":                    "",
			"tlt8":                   strings.Join([]string{c.Ref, b.Ref, a.Ref}, " "),
			"x\x00\xff":              "",
			strings.Repeat("9", 400): "",
		} {
			p, err := s.Search(t.Context(), h.business, FullView(), text, 10)
			if got := refs(t, p, err); got != want {
				t.Errorf("%q: %q, not %q", text, got, want)
			}
		}
	})
}

func TestTotals(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		start := noon.Truncate(24 * time.Hour).Add(-3 * time.Hour) // midnight in Nairobi
		now := start.Add(10*time.Hour + 30*time.Minute)
		day := Period{Start: start, Step: time.Hour, Steps: 24, Back: 7 * 24 * time.Hour}
		if d, err := s.Totals(t.Context(), h.business, everything, "", day, now); err != nil || len(d.Accounts) != 0 || len(d.Sums) != 24 || len(d.Numbers) != 0 {
			t.Fatal(d, err)
		}
		at := func(ref string, when time.Time, amount int64) Payment {
			p := pay(ref)
			p.Time, p.Amount = when, amount
			return p
		}
		week := start.Add(-7 * 24 * time.Hour)
		out := at("OUT", start.Add(9*time.Hour), 9_999)
		out.Direction = "sent"
		record(t, s, h,
			at("FIRST", start, 1), at("LAST", start.Add(24*time.Hour-time.Millisecond), 20), at("TEN", start.Add(10*time.Hour), 300), at("TEN2", start.Add(10*time.Hour+time.Minute), 4_000),
			at("YESTERDAY", start.Add(-time.Millisecond), 50_000), at("TOMORROW", start.Add(24*time.Hour), 600_000), out,
			at("OLD", week.Add(10*time.Hour), 7), at("OLDER", week.Add(10*time.Hour+31*time.Minute), 80), at("OLDEST", week.Add(-time.Millisecond), 900))
		d, err := s.Totals(t.Context(), h.business, everything, "", day, now)
		must(t, err)
		if d.Accounts[0] != (AccountTotal{"mpesa", 4_321, 4}) || d.Sums[0] != 1 || d.Sums[23] != 20 || d.Sums[10] != 4_300 || d.Before[10] != 87 || d.BeforeSoFar != 7 ||
			len(d.Numbers) != 1 || d.Numbers[0].Amount != 4_321 {
			t.Fatalf("%+v", d)
		}

		week7 := Period{Start: start.Add(-6 * 24 * time.Hour), Step: 24 * time.Hour, Steps: 7, Back: 7 * 24 * time.Hour}
		d, err = s.Totals(t.Context(), h.business, everything, "", week7, now)
		must(t, err)
		if d.Accounts[0].Count != 5 || d.Sums[6] != 4_321 || d.Sums[5] != 50_000 || d.Before[6] != 87 || d.Before[5] != 900 || d.BeforeSoFar != 907 {
			t.Fatalf("%+v", d)
		}
	})
}

func inTill(p Payment, direction string) Payment {
	p.Account, p.Direction = "till", direction
	return p
}

func TestATillAndMPESAAreNeverAdded(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		start := noon.Truncate(24 * time.Hour).Add(-3 * time.Hour)
		day := Period{Start: start, Step: time.Hour, Steps: 24, Back: 7 * 24 * time.Hour}
		mpesa, deposit := pay("M1"), pay("M2")
		mpesa.Amount, deposit.Direction = 70, "deposited"
		till := pay("T1")
		till.Amount = 5_000
		// The two messages of a settlement have the same code, time and amount.
		record(t, s, h, mpesa, deposit, inTill(till, "received"), inTill(pay("S"), "settlement_in"), inTill(pay("S"), "settlement_out"), inTill(pay("W"), "withdrawn"))
		both := []AccountTotal{{"till", 5_000, 1}, {"mpesa", 70, 1}}
		for account, sum := range map[string]int64{"": 5_000, "till": 5_000, "mpesa": 70, "other": 0} {
			d, err := s.Totals(t.Context(), h.business, everything, account, day, noon)
			must(t, err)
			if !slices.Equal(d.Accounts, both) || d.Sums[12] != sum || len(d.Numbers) != 2 || d.Numbers[0].Account != "till" || d.Numbers[1].Amount != 70 {
				t.Fatalf("%q: %+v", account, d)
			}
		}
		if all, err := s.Overviews(t.Context(), Person{Role: Owner}, start); err != nil || all[0].Received != 70 || all[0].Till != 5_000 {
			t.Fatal(all, err)
		}
		for want, f := range map[string]Filter{
			"W S S T1": {Account: "till"},
			"M2 M1":    {Account: "mpesa"},
			"T1 M1":    {In: true},
			"W":        {Out: true},
			"S S M2":   {Moved: true},
		} {
			p, err := s.Payments(t.Context(), h.business, FullView(), f, 10)
			if got := refs(t, p, err); got != want {
				t.Errorf("%+v: %q, not %q", f, got, want)
			}
		}
	})
}

func TestWatchTellsAfterItIsStored(t *testing.T) {
	s := open(t, options(t))
	h := newShop(t, s)
	changed, stop := s.Watch(h.business, "per_1")
	told := func() bool {
		select {
		case <-changed:
			return true
		default:
			return false
		}
	}
	if told() {
		t.Fatal("nothing happened yet")
	}
	record(t, s, h, pay("EXP1"))
	record(t, s, h, pay("EXP2")) // not waited for, though nobody looked
	if !told() || told() {
		t.Fatal("not told once")
	}
	must(t, s.Heard(t.Context(), h.business, h.sender.ID, noon, false))
	if !told() {
		t.Fatal("not told about a test")
	}
	if n, err := s.Numbers(t.Context(), h.business); err != nil || !n[0].Heard.Equal(noon) {
		t.Fatal(n, err)
	}
	stop()
	record(t, s, h, pay("EXP3"))
	if told() || len(s.watching.of) != 0 {
		t.Fatal("still watching")
	}
}
