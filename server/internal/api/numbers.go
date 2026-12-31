package api

import (
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/davidamunga/pesacast/server/internal/store"
)

type number struct {
	numberName
	Phone string `json:"phone"`
	// HeardAt is the last contact. It says whether the phone is on only if it also checks in.
	HeardAt *time.Time  `json:"heard_at,omitempty"`
	Waiting bool        `json:"waiting"`
	State   *phoneState `json:"phone_state,omitempty"`
}

type phoneState struct {
	Offline  bool      `json:"offline"`
	HeardAt  time.Time `json:"heard_at"`
	Battery  *int      `json:"battery,omitempty"`
	Charging bool      `json:"charging"`
	Reads    bool      `json:"reads_messages"`
	Unsent   int       `json:"unsent"`
	Version  string    `json:"app_version,omitempty"`
}

// offlineAfter allows for two check-ins that did not come, because Android may put one off for some
// minutes (ADR-0045).
const offlineAfter = 45 * time.Minute

func numberOut(n store.Number, now time.Time) number {
	out := number{numberName: numberName{n.ID, n.Name}, Phone: n.Phone, Waiting: n.Waiting}
	if !n.Heard.IsZero() {
		out.HeardAt = &n.Heard
	}
	if p := n.State; p != nil {
		out.State = &phoneState{now.Sub(p.Heard) > offlineAfter, p.Heard, p.Battery, p.Charging, p.Reads, p.Unsent, p.Version}
	}
	return out
}

func (a *admin) numbers(_ http.ResponseWriter, r *http.Request, b store.BusinessID, v store.View) (any, error) {
	all, err := a.Store.Numbers(r.Context(), b)
	if err != nil {
		return nil, err
	}
	all = slices.DeleteFunc(all, func(n store.Number) bool { return !v.Allows(n.ID) })
	list := make([]number, len(all)) // never null in JSON
	for i, n := range all {
		list[i] = numberOut(n, a.Now())
	}
	return list, nil
}

type numberDetails struct {
	number
	Latest *paymentOut `json:"latest,omitempty"`
}

// oneNumber is the one in the address, if they may see it.
func (a *admin) oneNumber(r *http.Request, b store.BusinessID, v store.View) (store.Number, error) {
	n, err := a.Store.Number(r.Context(), b, r.PathValue("number"))
	if err == nil && !v.Allows(n.ID) {
		return store.Number{}, store.ErrNotFound
	}
	return n, err
}

func (a *admin) number(_ http.ResponseWriter, r *http.Request, b store.BusinessID, v store.View) (any, error) {
	n, err := a.oneNumber(r, b, v)
	if err != nil {
		return nil, err
	}
	latest, err := a.Store.Payments(r.Context(), b, v, store.Filter{NumberID: n.ID, In: true}, 1)
	if err != nil {
		return nil, err
	}
	d := numberDetails{number: numberOut(n, a.Now())}
	if len(latest) > 0 {
		p := out(latest[0])
		d.Latest = &p
	}
	return d, nil
}

func readNumber(w http.ResponseWriter, r *http.Request) (name, phone string, err error) {
	var form struct{ Name, Phone string }
	if err := read(w, r, &form); err != nil {
		return "", "", err
	}
	name, phone = cleanName(form.Name), cleanName(form.Phone)
	if why := badName(name); why != "" {
		return "", "", invalid("name", why)
	}
	// A phone number or a till. It is only shown, so it may be written as people write it.
	if !strings.ContainsFunc(phone, unicode.IsDigit) || utf8.RuneCountInString(phone) > maxPhone {
		return "", "", invalid("phone", "Enter the phone or till number, like 0712 345 678.")
	}
	return name, phone, nil
}

// connection is what to enter on the phone. The token and secret are shown only in this answer.
type connection struct {
	Number string `json:"number"`
	// Address is empty if the server was not told its own. The page then knows better: it is open.
	Address string `json:"address"`
	Path    string `json:"path"`
	Token   string `json:"token"`
	Secret  string `json:"secret"`
	// Code is for a setup link, which gives the phone the rest (ADR-0044).
	Code    string `json:"connect_code"`
	Seconds int    `json:"connect_seconds"`
}

func (a *admin) connection(r *http.Request, b store.BusinessID, numberID string, s store.NewSender) (any, error) {
	code, err := a.Store.NewConnectCode(r.Context(), b, s, a.Now())
	if err != nil {
		return nil, err
	}
	address, err := a.publicAddress(r)
	if err != nil {
		return nil, err
	}
	return connection{numberID, address, "/in/" + numberID, s.Token, s.Secret, code, int(store.ConnectLasts.Seconds())}, nil
}

func (a *admin) addNumber(w http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	name, phone, err := readNumber(w, r)
	if err != nil {
		return nil, err
	}
	n, err := a.Store.AddNumber(r.Context(), b, name, phone)
	if err != nil {
		return nil, err
	}
	s, err := a.Store.AddSender(r.Context(), b, n.ID)
	if err != nil {
		return nil, err // the number is there, and its page offers to connect a phone
	}
	a.Log.Info("a number was added", "number", n.ID, "sender", s.ID)
	return a.connection(r, b, n.ID, s)
}

func (a *admin) changeNumber(w http.ResponseWriter, r *http.Request, b store.BusinessID, v store.View) (any, error) {
	name, phone, err := readNumber(w, r)
	if err != nil {
		return nil, err
	}
	n, err := a.oneNumber(r, b, v)
	if err != nil {
		return nil, err
	}
	return nil, a.Store.ChangeNumber(r.Context(), b, n.ID, name, phone)
}

func (a *admin) removeNumber(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	n, err := a.Store.Number(r.Context(), b, r.PathValue("number"))
	if err != nil {
		return nil, err
	}
	if err := a.Store.RemoveNumber(r.Context(), b, n.ID); err != nil {
		return nil, err
	}
	a.Log.Info("a number was removed", "number", n.ID)
	return nil, nil
}

func (a *admin) replacePhone(_ http.ResponseWriter, r *http.Request, b store.BusinessID, v store.View) (any, error) {
	n, err := a.oneNumber(r, b, v)
	if err != nil {
		return nil, err
	}
	s, err := a.Store.ReplaceSender(r.Context(), b, n.ID)
	if err != nil {
		return nil, err
	}
	a.Log.Info("a new phone may connect", "number", n.ID, "sender", s.ID)
	return a.connection(r, b, n.ID, s)
}
