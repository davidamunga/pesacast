package api

import (
	"net/http"
	"slices"
	"time"

	"github.com/davidamunga/pesacast/server/internal/store"
)

// permission is something that a role may do. All but runServer are about the businesses and numbers
// that a person was given.
type permission string

const (
	seePayments permission = "see payments" // that came in, lately
	seeFigures  permission = "see figures"  // also totals, money out, fees, balances, any day, and exports
	runNumbers  permission = "run numbers"  // change them, and connect another phone
	runBusiness permission = "run business" // its name and look, and new numbers. Only with every number
	runServer   permission = "run server"   // everything else
)

// may is the only place that says what a role can do (ADR-0039). A role that is not in it can do
// nothing. TestEveryRouteAsEveryRole says what this comes to for each route.
var may = map[string][]permission{
	store.Owner:   {seePayments, seeFigures, runNumbers, runBusiness, runServer},
	store.Manager: {seePayments, seeFigures, runNumbers, runBusiness},
	store.Finance: {seePayments, seeFigures},
	store.Viewer:  {seePayments},
}

func can(p store.Person, do permission) bool { return slices.Contains(may[p.Role], do) }

// ruled says who needs more than a password when an owner decides so: those who can change something.
func ruled(p store.Person) bool { return can(p, runNumbers) }

// lookBack is how many days before today someone without the figures sees.
const lookBack = 7

var errNotAllowed = &refusal{Status: http.StatusForbidden, Code: "not_allowed", Message: "You do not have access to this. Ask an owner."}

// needs is for a route that is not about one business.
func (a *admin) needs(do permission, next handler) handler {
	return a.needsSelf(do, func(w http.ResponseWriter, r *http.Request, _ store.Person) (any, error) {
		return next(w, r)
	})
}

// needsSelf is for such a route that has to know who asks.
func (a *admin) needsSelf(do permission, next func(w http.ResponseWriter, r *http.Request, p store.Person) (any, error)) handler {
	return a.self(func(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
		if !can(p, do) {
			return nil, errNotAllowed
		}
		if err := a.mustSetUp(r, p); err != nil {
			return nil, err
		}
		return next(w, r, p)
	})
}

// of is for a route about one business.
func (a *admin) of(do permission, next func(w http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error)) handler {
	return a.ofView(do, func(w http.ResponseWriter, r *http.Request, b store.BusinessID, _ store.View) (any, error) {
		return next(w, r, b)
	})
}

// ofSelf is for such a route that has to know who asks.
func (a *admin) ofSelf(do permission, next func(w http.ResponseWriter, r *http.Request, b store.BusinessID, p store.Person) (any, error)) handler {
	return a.needsSelf(do, func(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
		b, _, err := a.view(r, p, do)
		if err != nil {
			return nil, err
		}
		return next(w, r, b, p)
	})
}

// ofView is for one that shows or changes payments or numbers, and so has to know which.
func (a *admin) ofView(do permission, next func(w http.ResponseWriter, r *http.Request, b store.BusinessID, v store.View) (any, error)) handler {
	return a.needsSelf(do, func(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
		b, v, err := a.view(r, p, do)
		if err != nil {
			return nil, err
		}
		return next(w, r, b, v)
	})
}

// view is what a person sees of the business in the address. One they were not given looks like one
// that does not exist.
func (a *admin) view(r *http.Request, p store.Person, do permission) (store.BusinessID, store.View, error) {
	if !can(p, do) {
		return "", store.View{}, errNotAllowed
	}
	b, err := a.Store.Business(r.Context(), store.BusinessID(r.PathValue("business")))
	if err != nil {
		return "", store.View{}, err
	}
	v, err := a.Store.Reach(r.Context(), b.ID, p)
	if err != nil {
		return "", store.View{}, err
	}
	if do == runBusiness && !v.EveryNumber {
		return "", store.View{}, errNotAllowed
	}
	if can(p, seeFigures) {
		v.MoneyOut, v.Balances, v.Fees = true, true, true
	} else {
		start, _ := a.startOfDay()
		v.Since = start.Add(-lookBack * 24 * time.Hour)
	}
	return b.ID, v, nil
}
