package store

import (
	"context"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/davidamunga/pesacast/server/internal/payment"
)

// Filter picks some of a business's payments. The zero value picks all.
type Filter struct {
	In, Out  bool // only money that came in, or that went out. What only moved is in neither
	Moved    bool // only that
	Account  string
	NumberID string
	From, To time.Time // To is not included
	Before   string    // the id of a payment: only older ones, to continue a list
}

const received = payment.Received

// moved are the directions of payment.Moved.
const moved = `'deposited', 'reversed', 'settlement_in', 'settlement_out'`

const paymentColumns = `p.id, p.number_id, n.name, n.phone, p.seq, p.ref, p.time, p.direction, p.account, p.type, p.currency, p.amount, p.party, p.balance, p.cost`

const selectPayments = `SELECT ` + paymentColumns + `
	FROM payments p JOIN numbers n ON n.id = p.number_id WHERE p.business_id = ? `

func scanPayment(r scanner) (p StoredPayment, err error) {
	var when int64
	err = r.Scan(&p.ID, &p.NumberID, &p.NumberName, &p.NumberPhone, &p.Seq, &p.Ref, &when, &p.Direction, &p.Account, &p.Type, &p.Currency, &p.Amount, &p.Party, &p.Balance, &p.Cost)
	p.Time = time.UnixMilli(when).UTC()
	return p, err
}

// Payments lists the newest first.
func (s *Store) Payments(ctx context.Context, business BusinessID, v View, f Filter, limit int) ([]StoredPayment, error) {
	query, args := v.payments(business)
	and := func(condition string, values ...any) {
		query += " AND " + condition
		args = append(args, values...)
	}
	if f.In {
		and(`p.direction = ?`, received)
	}
	if f.Out {
		and(`p.direction NOT IN (?, `+moved+`)`, received)
	}
	if f.Moved {
		and(`p.direction IN (` + moved + `)`)
	}
	if f.Account != "" {
		and(`p.account = ?`, clean(f.Account))
	}
	if f.NumberID != "" {
		and(`p.number_id = ?`, clean(f.NumberID))
	}
	if !f.From.IsZero() {
		and(`p.time >= ?`, f.From.UnixMilli())
	}
	if !f.To.IsZero() {
		and(`p.time < ?`, f.To.UnixMilli())
	}
	if f.Before != "" {
		and(`(p.time, p.seq) < (SELECT time, seq FROM payments WHERE id = ? AND business_id = ?)`, clean(f.Before), business)
	}
	return v.hideAll(list(ctx, s, scanPayment, query+` ORDER BY p.time DESC, p.seq DESC LIMIT ?`, append(args, limit)...))
}

// Payment finds one by its id.
func (s *Store) Payment(ctx context.Context, business BusinessID, v View, id string) (StoredPayment, error) {
	query, args := v.payments(business)
	p, err := scanPayment(s.queryRow(ctx, query+` AND p.id = ?`, append(args, clean(id))...))
	v.hide(&p)
	return p, notFound(err)
}

const maxWords = 8

// Search finds payments by code, name or amount, newest first. Every word has to be in the code or
// the name, in any order: messages are not careful with spaces.
func (s *Store) Search(ctx context.Context, business BusinessID, v View, text string, limit int) ([]StoredPayment, error) {
	text = strings.ToLower(clean(text))
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil, nil
	}
	words = words[:min(len(words), maxWords)]
	query, args := v.payments(business)
	found := make([]string, len(words))
	for i, w := range words {
		found[i] = `p.search LIKE ? ESCAPE '!'`
		args = append(args, "%"+strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(w)+"%")
	}
	where := `(` + strings.Join(found, " AND ") + `)`
	if cents, ok := amount(text); ok {
		where = `(` + where + ` OR p.amount = ?)`
		args = append(args, cents)
	}
	return v.hideAll(list(ctx, s, scanPayment, query+` AND `+where+` ORDER BY p.time DESC, p.seq DESC LIMIT ?`, append(args, limit)...))
}

// amount reads "1200", "1,200.50" or "KES 1,200" as cents.
func amount(text string) (int64, bool) {
	text = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(text, "kes"), "ksh"))
	n, err := strconv.ParseFloat(strings.ReplaceAll(text, ",", ""), 64)
	if err != nil || n < 0 || n > 1e13 || strings.Trim(text, "0123456789.,") != "" {
		return 0, false
	}
	return int64(math.Round(n * 100)), true
}

// Period is a row of equal steps, like the 24 hours of a day, and the same row some time before.
type Period struct {
	Start time.Time
	Step  time.Duration
	Steps int
	Back  time.Duration // how much earlier the row to compare with is
}

// Totals is what came in. The accounts are never added, because money can go from one to the other.
type Totals struct {
	Accounts    []AccountTotal // those with anything in the period or the one before, a till first
	Account     string         // the one that the rest is about
	Sums        []int64        // one for each step
	Before      []int64
	BeforeSoFar int64         // of Before, up to the same moment
	Numbers     []NumberTotal // in every account
}

type AccountTotal struct {
	Account string
	Amount  int64
	Count   int
}

type NumberTotal struct {
	ID, Name, Account string
	Amount            int64
}

// Totals adds up one account, or the first that has something if account is empty. Of the access it
// follows only the numbers. Whether they may see totals at all is for the caller.
func (s *Store) Totals(ctx context.Context, business BusinessID, a Access, account string, p Period, now time.Time) (t Totals, err error) {
	end, back := p.Start.Add(p.Step*time.Duration(p.Steps)), p
	only, numbers := a.only()
	back.Start = p.Start.Add(-p.Back)
	t.Accounts, err = list(ctx, s, func(r scanner) (one AccountTotal, err error) {
		return one, r.Scan(&one.Account, &one.Amount, &one.Count)
	}, `SELECT account, CAST(SUM(CASE WHEN time >= ? THEN amount ELSE 0 END) AS BIGINT), COUNT(CASE WHEN time >= ? THEN 1 END)
		FROM payments p WHERE business_id = ? AND direction = ? AND time >= ? AND time < ?`+only+` GROUP BY account ORDER BY account DESC`,
		append([]any{p.Start.UnixMilli(), p.Start.UnixMilli(), business, received, back.Start.UnixMilli(), end.UnixMilli()}, numbers...)...)
	if err != nil {
		return t, err
	}
	t.Account = clean(account)
	if t.Account == "" {
		t.Account = payment.MPESA
		if len(t.Accounts) > 0 {
			t.Account = t.Accounts[0].Account
		}
	}
	if t.Sums, err = s.sums(ctx, business, a, t.Account, p, end); err != nil {
		return t, err
	}
	if t.Before, err = s.sums(ctx, business, a, t.Account, back, end.Add(-p.Back)); err != nil {
		return t, err
	}
	soFar, err := s.sums(ctx, business, a, t.Account, back, now.Add(-p.Back))
	if err != nil {
		return t, err
	}
	for _, amount := range soFar {
		t.BeforeSoFar += amount
	}
	t.Numbers, err = list(ctx, s, func(r scanner) (n NumberTotal, err error) {
		return n, r.Scan(&n.ID, &n.Name, &n.Account, &n.Amount)
	}, `SELECT n.id, n.name, p.account, CAST(SUM(p.amount) AS BIGINT) AS total FROM payments p JOIN numbers n ON n.id = p.number_id
		WHERE p.business_id = ? AND p.direction = ? AND p.time >= ? AND p.time < ?`+only+`
		GROUP BY n.id, n.name, p.account ORDER BY total DESC, n.id, p.account DESC`, append([]any{business, received, p.Start.UnixMilli(), end.UnixMilli()}, numbers...)...)
	return t, err
}

func (s *Store) sums(ctx context.Context, business BusinessID, a Access, account string, p Period, to time.Time) (sums []int64, err error) {
	type step struct{ at, sum int64 }
	only, numbers := a.only()
	all, err := list(ctx, s, func(r scanner) (v step, err error) {
		return v, r.Scan(&v.at, &v.sum)
	}, `SELECT (time - ?) / ? AS step, CAST(SUM(amount) AS BIGINT) FROM payments p
		WHERE business_id = ? AND direction = ? AND account = ? AND time >= ? AND time < ?`+only+` GROUP BY 1`,
		append([]any{p.Start.UnixMilli(), p.Step.Milliseconds(), business, received, account, p.Start.UnixMilli(), to.UnixMilli()}, numbers...)...)
	sums = make([]int64, p.Steps)
	for _, v := range all {
		sums[v.at] = v.sum
	}
	return sums, err
}

// watchers are the live pages that are open.
type watchers struct {
	mu sync.Mutex
	of map[string]map[chan struct{}]bool // by the id of a business or a person
}

// Watch gives a channel that gets a value after something arrived for a business, or after what the
// person who watches may see was changed. It does not say what: whoever watches asks again, so
// permissions are checked in one place. Several arrivals can come as one value.
func (s *Store) Watch(business BusinessID, personID string) (changed <-chan struct{}, stop func()) {
	c, w := make(chan struct{}, 1), &s.watching
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.of == nil {
		w.of = map[string]map[chan struct{}]bool{}
	}
	about := []string{string(business), personID}
	for _, id := range about {
		if w.of[id] == nil {
			w.of[id] = map[chan struct{}]bool{}
		}
		w.of[id][c] = true
	}
	return c, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		for _, id := range about {
			if delete(w.of[id], c); len(w.of[id]) == 0 {
				delete(w.of, id)
			}
		}
	}
}

func (w *watchers) tell(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for c := range w.of[id] {
		select {
		case c <- struct{}{}:
		default: // it has not looked since the last one
		}
	}
}
