package api

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/davidamunga/pesacast/server/internal/auth"
	"github.com/davidamunga/pesacast/server/internal/deliver"
	"github.com/davidamunga/pesacast/server/internal/payment"
	"github.com/davidamunga/pesacast/server/internal/store"
)

// public answers under /v1, for other people's scripts. Unlike /api it is a promise: things can be
// added to it, but nothing may be renamed, removed or changed in meaning. See ADR-0023.
type public struct {
	admin // for how it answers

	byKey, wrong auth.Limit
}

const (
	usualPage = 25
	maxPage   = 100
)

var errNoKey = &refusal{Status: http.StatusUnauthorized, Code: "no_key", Message: "Send a working API key, as Authorization: Bearer pck_…"}

func newPublic(o Options, from *visitors) http.Handler {
	p := &public{admin: admin{Options: o, from: from},
		byKey: auth.Limit{Burst: 120, Every: 500 * time.Millisecond},
		wrong: auth.Limit{Burst: 20, Every: 10 * time.Second},
	}
	mux := http.NewServeMux()
	for pattern, h := range p.routes() {
		mux.HandleFunc(pattern, p.answer(h))
	}
	mux.HandleFunc("/v1/", p.answer(func(http.ResponseWriter, *http.Request) (any, error) { return nil, errNoSuch }))
	return withPattern(mux)
}

func (p *public) routes() map[string]handler {
	return map[string]handler{
		"GET /v1/payments":           p.with(p.payments),
		"GET /v1/payments/{payment}": p.with(p.payment),
		"GET /v1/numbers":            p.with(p.numbers),
	}
}

type keyed func(r *http.Request, b store.BusinessID, a store.Access) (any, error)

func (p *public) with(next keyed) handler {
	return func(w http.ResponseWriter, r *http.Request) (any, error) {
		now := p.Now()
		network, sure := p.from.address(r)
		if wait := p.wrong.Wait(network, now); sure && wait > 0 {
			return nil, tooSoon(wait)
		}
		kind, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		token = strings.TrimSpace(token)
		if !strings.EqualFold(kind, "Bearer") || !strings.HasPrefix(token, "pck_") {
			token = ""
		}
		var b store.BusinessID
		var k store.Key
		err := store.ErrNotFound
		if token != "" {
			b, k, err = p.Store.KeyByToken(r.Context(), token, now)
		}
		if errors.Is(err, store.ErrNotFound) {
			p.wrong.Take(network, now)
			w.Header().Set("WWW-Authenticate", "Bearer")
			return nil, errNoKey
		}
		if err != nil {
			return nil, err
		}
		if wait := p.byKey.Take(k.ID, now); wait > 0 {
			return nil, &refusal{Status: http.StatusTooManyRequests, Code: "slow_down", Wait: wait, Message: "Too many requests with this key. Wait as long as Retry-After says."}
		}
		return next(r, b, k.Access)
	}
}

var errAhead = &refusal{Status: http.StatusConflict, Code: "after_too_high", Message: "No payment has had this seq yet, so an older backup was probably put back. Start again from after=0, and skip the payments that you already have."}

func badQuery(message string) error {
	return &refusal{Status: http.StatusBadRequest, Code: "bad_request", Message: message}
}

type paymentPage struct {
	Payments []deliver.Item `json:"payments"`
	Next     int64          `json:"next"`
	More     bool           `json:"more"`
}

func (p *public) payments(r *http.Request, b store.BusinessID, a store.Access) (any, error) {
	q, limit, err := readQuery(r.URL.RawQuery)
	if err != nil {
		return nil, err
	}
	all, err := p.Store.PaymentsFor(r.Context(), b, a, q, limit+1)
	if err != nil {
		return nil, err
	}
	page := paymentPage{Payments: []deliver.Item{}, Next: max(q.After, q.Before), More: len(all) > limit}
	for _, one := range all[:min(len(all), limit)] {
		page.Payments = append(page.Payments, deliver.NewItem(one))
		page.Next = one.Seq
	}
	if len(all) == 0 && q.After > 0 {
		// An empty answer would look like "nothing new", for ever.
		if last, err := p.Store.LastSeq(r.Context(), b); err != nil {
			return nil, err
		} else if q.After > last {
			return nil, errAhead
		}
	}
	return page, nil
}

// readQuery refuses what it does not know. A filter that is misspelled and then ignored could make a
// script take one payment for another.
func readQuery(raw string) (q store.Query, limit int, err error) {
	limit = usualPage
	values, err := url.ParseQuery(raw)
	if err != nil {
		return q, 0, badQuery("The address could not be read.")
	}
	q.Newest = !values.Has("after")
	if values.Has("after") && values.Has("before") {
		return q, 0, badQuery("Use after or before, not both.")
	}
	for name, all := range values {
		if len(all) > 1 {
			return q, 0, badQuery("Give each parameter once.")
		}
		v := strings.TrimSpace(all[0])
		switch name {
		case "after", "before":
			seq, err := strconv.ParseInt(v, 10, 64)
			if err != nil || seq < 0 || name == "before" && seq == 0 {
				return q, 0, badQuery(name + " must be the seq of a payment.")
			}
			if name == "after" {
				q.After = seq
			} else {
				q.Before = seq
			}
		case "limit":
			if limit, err = strconv.Atoi(v); err != nil || limit < 1 || limit > maxPage {
				return q, 0, badQuery("limit must be from 1 to 100.")
			}
		case "ref":
			q.Ref = strings.ToUpper(v)
		case "number":
			q.NumberID = v
		case "direction":
			q.Direction = v
		case "account":
			q.Account = strings.ToLower(v)
		case "from", "to":
			t, err := readTime(v)
			if err != nil {
				return q, 0, badQuery(name + " must be a day like 2026-12-29, or a time like 2026-12-29T14:03:00+03:00.")
			}
			if name == "from" {
				q.From = t
			} else {
				q.To = t
			}
		default:
			return q, 0, badQuery("There is no such parameter. Use after, before, limit, ref, number, account, direction, from or to.")
		}
		if v == "" {
			return q, 0, badQuery(name + " is empty. Leave it out instead.")
		}
	}
	return q, limit, nil
}

// readTime reads a moment, or the start of a day in Kenya.
func readTime(v string) (time.Time, error) {
	if t, err := time.ParseInLocation(time.DateOnly, v, payment.Nairobi); err == nil {
		return t, nil
	}
	// A plus that was not escaped arrives as a space.
	return time.Parse(time.RFC3339, strings.ReplaceAll(v, " ", "+"))
}

func (p *public) payment(r *http.Request, b store.BusinessID, a store.Access) (any, error) {
	one, err := p.Store.PaymentFor(r.Context(), b, a, r.PathValue("payment"))
	if err != nil {
		return nil, err
	}
	return deliver.NewItem(one), nil
}

type publicNumber struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Phone   string     `json:"phone"`
	HeardAt *time.Time `json:"heard_at,omitempty"`
}

func (p *public) numbers(r *http.Request, b store.BusinessID, a store.Access) (any, error) {
	all, err := p.Store.Numbers(r.Context(), b)
	if err != nil {
		return nil, err
	}
	all = slices.DeleteFunc(all, func(n store.Number) bool { return !a.Allows(n.ID) })
	list := make([]publicNumber, len(all))
	for i, n := range all {
		list[i] = publicNumber{n.ID, n.Name, n.Phone, at(n.Heard)}
	}
	return map[string]any{"numbers": list}, nil
}
