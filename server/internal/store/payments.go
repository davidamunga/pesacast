package store

import (
	"context"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Filter picks some of a business's payments. The zero value picks all.
type Filter struct {
	In, Out  bool // only money that came in, or that went out
	NumberID string
	From, To time.Time // To is not included
	Before   string    // the id of a payment: only older ones, to continue a list
}

const received = "received"

const paymentColumns = `p.id, p.number_id, n.name, n.phone, p.seq, p.ref, p.time, p.direction, p.type, p.currency, p.amount, p.party, p.balance, p.cost`

const selectPayments = `SELECT ` + paymentColumns + `
	FROM payments p JOIN numbers n ON n.id = p.number_id WHERE p.business_id = ? `

func scanPayment(r scanner) (p StoredPayment, err error) {
	var when int64
	err = r.Scan(&p.ID, &p.NumberID, &p.NumberName, &p.NumberPhone, &p.Seq, &p.Ref, &when, &p.Direction, &p.Type, &p.Currency, &p.Amount, &p.Party, &p.Balance, &p.Cost)
	p.Time = time.UnixMilli(when).UTC()
	return p, err
}

// Payments lists the newest first.
func (s *Store) Payments(ctx context.Context, business BusinessID, f Filter, limit int) ([]StoredPayment, error) {
	query, args := selectPayments, []any{business}
	and := func(condition string, values ...any) {
		query += " AND " + condition
		args = append(args, values...)
	}
	if f.In {
		and(`p.direction = ?`, received)
	}
	if f.Out {
		and(`p.direction <> ?`, received)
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
	return list(ctx, s, scanPayment, query+` ORDER BY p.time DESC, p.seq DESC LIMIT ?`, append(args, limit)...)
}

// Payment finds one by its id.
func (s *Store) Payment(ctx context.Context, business BusinessID, id string) (StoredPayment, error) {
	p, err := scanPayment(s.queryRow(ctx, selectPayments+`AND p.id = ?`, business, clean(id)))
	return p, notFound(err)
}

const maxWords = 8

// Search finds payments by code, name or amount, newest first. Every word has to be in the code or
// the name, in any order: messages are not careful with spaces.
func (s *Store) Search(ctx context.Context, business BusinessID, text string, limit int) ([]StoredPayment, error) {
	text = strings.ToLower(clean(text))
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil, nil
	}
	words = words[:min(len(words), maxWords)]
	found, args := make([]string, len(words)), []any{business}
	for i, w := range words {
		found[i] = `p.search LIKE ? ESCAPE '!'`
		args = append(args, "%"+strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(w)+"%")
	}
	where := `(` + strings.Join(found, " AND ") + `)`
	if cents, ok := amount(text); ok {
		where = `(` + where + ` OR p.amount = ?)`
		args = append(args, cents)
	}
	return list(ctx, s, scanPayment, selectPayments+`AND `+where+` ORDER BY p.time DESC, p.seq DESC LIMIT ?`, append(args, limit)...)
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

// Totals is what came in.
type Totals struct {
	Count       int
	Sums        []int64 // one for each step
	Before      []int64
	BeforeSoFar int64 // of Before, up to the same moment
	Numbers     []NumberTotal
}

type NumberTotal struct {
	ID, Name string
	Amount   int64
}

func (s *Store) Totals(ctx context.Context, business BusinessID, p Period, now time.Time) (t Totals, err error) {
	end, back := p.Start.Add(p.Step*time.Duration(p.Steps)), p
	back.Start = p.Start.Add(-p.Back)
	if t.Sums, t.Count, err = s.sums(ctx, business, p, end); err != nil {
		return t, err
	}
	if t.Before, _, err = s.sums(ctx, business, back, end.Add(-p.Back)); err != nil {
		return t, err
	}
	soFar, _, err := s.sums(ctx, business, back, now.Add(-p.Back))
	if err != nil {
		return t, err
	}
	for _, amount := range soFar {
		t.BeforeSoFar += amount
	}
	t.Numbers, err = list(ctx, s, func(r scanner) (n NumberTotal, err error) {
		return n, r.Scan(&n.ID, &n.Name, &n.Amount)
	}, `SELECT n.id, n.name, CAST(SUM(p.amount) AS BIGINT) AS total FROM payments p JOIN numbers n ON n.id = p.number_id
		WHERE p.business_id = ? AND p.direction = ? AND p.time >= ? AND p.time < ?
		GROUP BY n.id, n.name ORDER BY total DESC, n.id`, business, received, p.Start.UnixMilli(), end.UnixMilli())
	return t, err
}

func (s *Store) sums(ctx context.Context, business BusinessID, p Period, to time.Time) (sums []int64, count int, err error) {
	type step struct {
		at, sum int64
		count   int
	}
	all, err := list(ctx, s, func(r scanner) (v step, err error) {
		return v, r.Scan(&v.at, &v.sum, &v.count)
	}, `SELECT (time - ?) / ? AS step, CAST(SUM(amount) AS BIGINT), COUNT(*) FROM payments
		WHERE business_id = ? AND direction = ? AND time >= ? AND time < ? GROUP BY 1`,
		p.Start.UnixMilli(), p.Step.Milliseconds(), business, received, p.Start.UnixMilli(), to.UnixMilli())
	sums = make([]int64, p.Steps)
	for _, v := range all {
		sums[v.at] = v.sum
		count += v.count
	}
	return sums, count, err
}

// watchers are the live pages that are open.
type watchers struct {
	mu sync.Mutex
	of map[BusinessID]map[chan struct{}]bool
}

// Watch gives a channel that gets a value after something arrived for a business. It does not say
// what: whoever watches asks again, so permissions are checked in one place. Several arrivals can
// come as one value.
func (s *Store) Watch(business BusinessID) (changed <-chan struct{}, stop func()) {
	c, w := make(chan struct{}, 1), &s.watching
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.of == nil {
		w.of = map[BusinessID]map[chan struct{}]bool{}
	}
	if w.of[business] == nil {
		w.of[business] = map[chan struct{}]bool{}
	}
	w.of[business][c] = true
	return c, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if delete(w.of[business], c); len(w.of[business]) == 0 {
			delete(w.of, business)
		}
	}
}

func (w *watchers) tell(business BusinessID) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for c := range w.of[business] {
		select {
		case c <- struct{}{}:
		default: // it has not looked since the last one
		}
	}
}
