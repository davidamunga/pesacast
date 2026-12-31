package store

import (
	"context"
	"time"
)

// View is what a signed-in person sees of a business. The zero value sees nothing.
type View struct {
	Access
	Fees  bool
	Since time.Time // nothing older, unless it is zero
}

// FullView leaves nothing out.
func FullView() View {
	return View{Access: Access{EveryNumber: true, MoneyOut: true, Balances: true}, Fees: true}
}

// Reach says which numbers of a business a person was given, or ErrNotFound if they have no part in
// it. For all but owners the rest of the view is empty: it depends on their role.
func (s *Store) Reach(ctx context.Context, business BusinessID, p Person) (v View, err error) {
	if p.Role == Owner {
		_, err = s.Business(ctx, business)
		return FullView(), err
	}
	if err = s.queryRow(ctx, `SELECT every_number FROM person_businesses WHERE person_id = ? AND business_id = ?`, p.ID, business).
		Scan(&v.EveryNumber); err != nil {
		return View{}, notFound(err)
	}
	// Also numbers that were removed from the business: their payments stay.
	v.Numbers, err = list(ctx, s, func(r scanner) (id string, err error) { return id, r.Scan(&id) },
		`SELECT number_id FROM person_numbers WHERE person_id = ? AND business_id = ? ORDER BY number_id`, p.ID, business)
	return v, err
}

func (v View) payments(business BusinessID) (query string, args []any) {
	query, args = allowed(v.Access, []any{business})
	if !v.Since.IsZero() {
		query += ` AND p.time >= ?`
		args = append(args, v.Since.UnixMilli())
	}
	return query, args
}

func (v View) hide(p *StoredPayment) {
	v.Access.hide(p)
	if !v.Fees {
		p.Cost = nil
	}
}

func (v View) hideAll(all []StoredPayment, err error) ([]StoredPayment, error) {
	for i := range all {
		v.hide(&all[i])
	}
	return all, err
}
