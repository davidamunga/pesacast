package store

import (
	"context"
	"slices"
	"strings"
	"time"
)

// Access is which of a business's payments someone gets.
type Access struct {
	EveryNumber bool     // also ones that are added later
	Numbers     []string // if not every one
	Account     string   // only this one, or empty for all
	MoneyOut    bool     // or only money that came in
	Balances    bool
}

const (
	kindKey     = "key"
	kindWebhook = "webhook"
)

const selectSubscriber = `s.id, s.name, s.every_number, s.account, s.money_out, s.balances, s.created_at`

func (t tx) addSubscriber(business BusinessID, id, kind, name string, a Access) error {
	if err := t.mustExist(`SELECT 1 FROM businesses WHERE id = ?`, business); err != nil {
		return err
	}
	if err := t.exec(`INSERT INTO subscribers (id, business_id, kind, name, every_number, account, money_out, balances, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, business, kind, clean(name), a.EveryNumber, clean(a.Account), a.MoneyOut, a.Balances, now()); err != nil {
		return err
	}
	return t.setNumbers(business, id, a)
}

// accessOf reads what a subscriber has, without numbers that were removed from the business.
func (t tx) accessOf(business BusinessID, id string) (name string, a Access, err error) {
	if err = t.queryRow(`SELECT name, every_number, account, money_out, balances FROM subscribers WHERE id = ? AND business_id = ?`, id, business).
		Scan(&name, &a.EveryNumber, &a.Account, &a.MoneyOut, &a.Balances); err != nil {
		return "", a, notFound(err)
	}
	a.Numbers, err = texts(t.ctx, t.tx, t.s.bind(`SELECT x.number_id FROM subscriber_numbers x JOIN numbers n ON n.id = x.number_id
		WHERE x.subscriber_id = ? AND x.business_id = ? AND n.removed_at IS NULL ORDER BY n.id`), id, business)
	return name, a, err
}

// setNumbers keeps numbers that were removed from the business. Nobody can choose them any more, so
// leaving them out says nothing, and their payments may still be waiting.
func (t tx) setNumbers(business BusinessID, id string, a Access) error {
	if a.EveryNumber {
		return t.exec(`DELETE FROM subscriber_numbers WHERE subscriber_id = ? AND business_id = ?`, id, business)
	}
	if err := t.exec(`DELETE FROM subscriber_numbers WHERE subscriber_id = ? AND business_id = ?
		AND number_id IN (SELECT id FROM numbers WHERE business_id = ? AND removed_at IS NULL)`, id, business, business); err != nil {
		return err
	}
	for _, number := range a.Numbers {
		if err := t.mustExist(activeNumber, clean(number), business); err != nil {
			return err
		}
		if err := t.exec(`INSERT INTO subscriber_numbers (business_id, subscriber_id, number_id) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`,
			business, id, clean(number)); err != nil {
			return err
		}
	}
	return nil
}

func (t tx) removeSubscriber(business BusinessID, id, kind string) error {
	if err := t.mustExist(`SELECT 1 FROM subscribers WHERE id = ? AND business_id = ? AND kind = ?`, id, business, kind); err != nil {
		return err
	}
	action := didRemoveKey
	if kind == kindWebhook {
		action = didRemoveWebhook
	}
	if err := t.note(action, business, "subscribers", id, ""); err != nil {
		return err
	}
	for _, query := range []string{
		`DELETE FROM deliveries WHERE webhook_id = ? AND business_id = ?`,
		`DELETE FROM webhooks WHERE id = ? AND business_id = ?`,
		`DELETE FROM subscriber_numbers WHERE subscriber_id = ? AND business_id = ?`,
		`DELETE FROM subscribers WHERE id = ? AND business_id = ?`,
	} {
		if err := t.exec(query, id, business); err != nil {
			return err
		}
	}
	return nil
}

// fillNumbers adds the numbers that each access is limited to.
func (s *Store) fillNumbers(ctx context.Context, business BusinessID, of map[string]*Access) error {
	type pair struct{ subscriber, number string }
	all, err := list(ctx, s, func(r scanner) (p pair, err error) {
		return p, r.Scan(&p.subscriber, &p.number)
	}, `SELECT x.subscriber_id, x.number_id FROM subscriber_numbers x JOIN numbers n ON n.id = x.number_id
		WHERE x.business_id = ? AND n.business_id = ? ORDER BY n.created_at, n.id`, business, business)
	for _, p := range all {
		if a := of[p.subscriber]; a != nil {
			a.Numbers = append(a.Numbers, p.number)
		}
	}
	return err
}

// Key lets a script read payments.
type Key struct {
	ID   string
	Name string
	End  string // the last characters of the token
	Access
	Created time.Time
	Used    time.Time // to a few minutes, or zero
}

const usedStep = 5 * time.Minute

// AddKey gives the token only now: the database keeps just its hash.
func (s *Store) AddKey(ctx context.Context, business BusinessID, name string, a Access) (id, token string, err error) {
	id, token = newID("key"), newID("pck")
	err = s.write(ctx, func(t tx) error {
		if err := t.addSubscriber(business, id, kindKey, name, a); err != nil {
			return err
		}
		if err := t.exec(`UPDATE subscribers SET token_hash = ?, token_end = ? WHERE id = ? AND business_id = ?`, hash(token), token[len(token)-4:], id, business); err != nil {
			return err
		}
		return t.note(didAddKey, business, "subscribers", id, "", a.sees()...)
	})
	if err != nil {
		return "", "", err
	}
	return id, token, nil
}

const selectKeys = `SELECT ` + selectSubscriber + `, s.token_end, s.last_used_at`

func scanKey(r scanner, more ...any) (k Key, err error) {
	var created int64
	var used *int64
	err = r.Scan(append([]any{&k.ID, &k.Name, &k.EveryNumber, &k.Account, &k.MoneyOut, &k.Balances, &created, &k.End, &used}, more...)...)
	k.Created = time.UnixMilli(created).UTC()
	k.Used = instant(used)
	return k, err
}

func instant(ms *int64) time.Time {
	if ms == nil {
		return time.Time{}
	}
	return time.UnixMilli(*ms).UTC()
}

func (s *Store) Keys(ctx context.Context, business BusinessID) ([]Key, error) {
	all, err := list(ctx, s, func(r scanner) (Key, error) { return scanKey(r) },
		selectKeys+` FROM subscribers s WHERE s.business_id = ? AND s.kind = ? ORDER BY s.created_at, s.id`, business, kindKey)
	if err != nil {
		return nil, err
	}
	of := map[string]*Access{}
	for i := range all {
		of[all[i].ID] = &all[i].Access
	}
	return all, s.fillNumbers(ctx, business, of)
}

func (s *Store) RemoveKey(ctx context.Context, business BusinessID, id string) error {
	return s.write(ctx, func(t tx) error { return t.removeSubscriber(business, clean(id), kindKey) })
}

// KeyByToken finds the key and its business. It also notes that the key is in use.
func (s *Store) KeyByToken(ctx context.Context, token string, at time.Time) (business BusinessID, k Key, err error) {
	k, err = scanKey(s.queryRow(ctx, selectKeys+`, s.business_id FROM subscribers s WHERE s.token_hash = ? AND s.kind = ?`, hash(token), kindKey), &business)
	if err != nil {
		return "", Key{}, notFound(err)
	}
	if err := s.fillNumbers(ctx, business, map[string]*Access{k.ID: &k.Access}); err != nil {
		return "", Key{}, err
	}
	if at.Sub(k.Used) >= usedStep {
		err = s.write(ctx, func(t tx) error {
			return t.exec(`UPDATE subscribers SET last_used_at = ? WHERE id = ? AND business_id = ?`, at.UnixMilli(), k.ID, business)
		})
	}
	return business, k, err
}

// Query picks payments for a script, in the order they were stored.
type Query struct {
	After, Before int64 // a seq that is not included, or 0
	Newest        bool  // newest first
	Ref           string
	NumberID      string
	Direction     string
	Account       string
	From, To      time.Time // To is not included
}

// PaymentsFor lists what someone may see. Balances they may not see are left out.
func (s *Store) PaymentsFor(ctx context.Context, business BusinessID, a Access, q Query, limit int) ([]StoredPayment, error) {
	query, args := allowed(a, []any{business})
	and := func(condition string, value any) {
		query += " AND " + condition
		args = append(args, value)
	}
	if q.After > 0 {
		and(`p.seq > ?`, q.After)
	}
	if q.Before > 0 {
		and(`p.seq < ?`, q.Before)
	}
	if q.Ref != "" {
		and(`p.ref = ?`, clean(q.Ref))
	}
	if q.NumberID != "" {
		and(`p.number_id = ?`, clean(q.NumberID))
	}
	if q.Direction != "" {
		and(`p.direction = ?`, clean(q.Direction))
	}
	if q.Account != "" {
		and(`p.account = ?`, clean(q.Account))
	}
	if !q.From.IsZero() {
		and(`p.time >= ?`, q.From.UnixMilli())
	}
	if !q.To.IsZero() {
		and(`p.time < ?`, q.To.UnixMilli())
	}
	order := ` ORDER BY p.seq LIMIT ?`
	if q.Newest {
		order = ` ORDER BY p.seq DESC LIMIT ?`
	}
	all, err := list(ctx, s, scanPayment, query+order, append(args, limit)...)
	for i := range all {
		a.hide(&all[i])
	}
	return all, err
}

// LastSeq is the highest seq that the business has given out.
func (s *Store) LastSeq(ctx context.Context, business BusinessID) (seq int64, err error) {
	err = s.queryRow(ctx, `SELECT last_seq FROM businesses WHERE id = ?`, business).Scan(&seq)
	return seq, notFound(err)
}

// PaymentFor is one payment, if they may see it.
func (s *Store) PaymentFor(ctx context.Context, business BusinessID, a Access, id string) (StoredPayment, error) {
	query, args := allowed(a, []any{business})
	p, err := scanPayment(s.queryRow(ctx, query+` AND p.id = ?`, append(args, clean(id))...))
	a.hide(&p)
	return p, notFound(err)
}

func allowed(a Access, args []any) (string, []any) {
	query := selectPayments
	if !a.MoneyOut {
		query += ` AND p.direction = ?`
		args = append(args, received)
	}
	if a.Account != "" {
		query += ` AND p.account = ?`
		args = append(args, a.Account)
	}
	only, numbers := a.only()
	return query + only, append(args, numbers...)
}

// only is the condition that keeps payments p to the numbers they may see.
func (a Access) only() (condition string, args []any) {
	if a.EveryNumber {
		return "", nil
	}
	for _, n := range a.Numbers {
		args = append(args, n)
	}
	// Never empty in SQL: no payment has a number without an id.
	return ` AND p.number_id IN (''` + strings.Repeat(`, ?`, len(a.Numbers)) + `)`, args
}

func (a Access) hide(p *StoredPayment) {
	if !a.Balances {
		p.Balance = nil
	}
}

// Allows says whether they may see this number.
func (a Access) Allows(numberID string) bool {
	return a.EveryNumber || slices.Contains(a.Numbers, numberID)
}
