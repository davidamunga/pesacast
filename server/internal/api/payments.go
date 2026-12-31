package api

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/davidamunga/pesacast/server/internal/payment"
	"github.com/davidamunga/pesacast/server/internal/store"
)

const (
	pageSize  = 25
	maxFound  = 50
	csvPage   = 500
	liveBeat  = 25 * time.Second // shorter than the minute after which proxies close a quiet connection
	livePause = time.Second      // between two events, when many payments arrive at once
	writeTime = 15 * time.Second
)

// written is what a handler returns if it has already answered.
type written struct{}

var errNoSuch = &refusal{Status: http.StatusNotFound, Code: "not_found", Message: "There is nothing here."}

// of is for a route about one business. Only owners can see them so far. When managers and viewers
// exist, this is where their businesses are checked.
func (a *admin) of(next func(w http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error)) handler {
	return a.ofSelf(func(w http.ResponseWriter, r *http.Request, b store.BusinessID, _ store.Person) (any, error) {
		return next(w, r, b)
	})
}

// ofSelf is for such a route that has to know who asks.
func (a *admin) ofSelf(next func(w http.ResponseWriter, r *http.Request, b store.BusinessID, p store.Person) (any, error)) handler {
	return a.ownerSelf(func(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
		b, err := a.Store.Business(r.Context(), store.BusinessID(r.PathValue("business")))
		if err != nil {
			return nil, err
		}
		return next(w, r, b.ID, p)
	})
}

type numberName struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Money is in whole cents.
type paymentOut struct {
	ID        string     `json:"id"`
	Ref       string     `json:"ref"`
	Time      time.Time  `json:"time"`
	Direction string     `json:"direction"`
	Account   string     `json:"account"`
	Currency  string     `json:"currency"`
	Amount    int64      `json:"amount"`
	Party     string     `json:"party"`
	Balance   *int64     `json:"balance,omitempty"`
	Cost      *int64     `json:"cost,omitempty"`
	Number    numberName `json:"number"`
}

func out(p store.StoredPayment) paymentOut {
	return paymentOut{p.ID, p.Ref, p.Time, p.Direction, p.Account, p.Currency, p.Amount, p.Party, p.Balance, p.Cost, numberName{p.NumberID, p.NumberName}}
}

func outAll(all []store.StoredPayment) []paymentOut {
	list := make([]paymentOut, len(all)) // never null in JSON
	for i, p := range all {
		list[i] = out(p)
	}
	return list
}

type paymentList struct {
	Payments []paymentOut `json:"payments"`
	More     bool         `json:"more"`
}

func cut(all []store.StoredPayment, limit int) paymentList {
	return paymentList{outAll(all[:min(len(all), limit)]), len(all) > limit}
}

func (a *admin) filter(r *http.Request) store.Filter {
	q := r.URL.Query()
	return store.Filter{In: q.Get("show") == "in", Out: q.Get("show") == "out", Moved: q.Get("show") == "moved", Account: q.Get("account"), NumberID: q.Get("number"), Before: q.Get("before")}
}

func (a *admin) payments(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	all, err := a.Store.Payments(r.Context(), b, a.filter(r), pageSize+1)
	if err != nil {
		return nil, err
	}
	return cut(all, pageSize), nil
}

// search is a POST so that names and codes stay out of the logs of a proxy.
func (a *admin) search(w http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	var form struct{ Text string }
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	all, err := a.Store.Search(r.Context(), b, form.Text, maxFound+1)
	if err != nil {
		return nil, err
	}
	return cut(all, maxFound), nil
}

func (a *admin) payment(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	p, err := a.Store.Payment(r.Context(), b, r.PathValue("payment"))
	if err != nil {
		return nil, err
	}
	return out(p), nil
}

type totals struct {
	Latest      *paymentOut    `json:"latest,omitempty"`
	Accounts    []accountTotal `json:"accounts"`
	Account     string         `json:"account"` // that the next four are about
	Received    int64          `json:"received"`
	Sums        []int64        `json:"sums"`
	Before      []int64        `json:"before"`
	BeforeSoFar int64          `json:"before_so_far"`
	Numbers     []numberTotal  `json:"numbers"`
}

type accountTotal struct {
	Account  string `json:"account"`
	Received int64  `json:"received"`
	Count    int    `json:"count"`
}

type numberTotal struct {
	numberName
	Account  string `json:"account"`
	Received int64  `json:"received"`
}

func (a *admin) startOfDay() (start, now time.Time) {
	now = a.Now().In(payment.Nairobi)
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, payment.Nairobi), now
}

const day = 24 * time.Hour // in Kenya, always

func (a *admin) totals(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	start, now := a.startOfDay()
	// The same weekday, because shops are busy on some days and not on others.
	period := store.Period{Start: start, Step: time.Hour, Steps: 24, Back: 7 * day}
	switch r.URL.Query().Get("period") {
	case "week":
		period = store.Period{Start: start.Add(-6 * day), Step: day, Steps: 7, Back: 7 * day}
	case "month":
		period = store.Period{Start: start.Add(-29 * day), Step: day, Steps: 30, Back: 30 * day}
	}
	all, err := a.Store.Totals(r.Context(), b, r.URL.Query().Get("account"), period, now)
	if err != nil {
		return nil, err
	}
	latest, err := a.Store.Payments(r.Context(), b, store.Filter{In: true}, 1)
	if err != nil {
		return nil, err
	}
	t := totals{Accounts: make([]accountTotal, len(all.Accounts)), Account: all.Account, Sums: all.Sums, Before: all.Before, BeforeSoFar: all.BeforeSoFar, Numbers: make([]numberTotal, len(all.Numbers))}
	for _, amount := range all.Sums {
		t.Received += amount
	}
	for i, one := range all.Accounts {
		t.Accounts[i] = accountTotal{one.Account, one.Amount, one.Count}
	}
	for i, n := range all.Numbers {
		t.Numbers[i] = numberTotal{numberName{n.ID, n.Name}, n.Account, n.Amount}
	}
	if len(latest) > 0 {
		p := out(latest[0])
		t.Latest = &p
	}
	return t, nil
}

func (a *admin) export(w http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	f := a.filter(r)
	start, now := a.startOfDay()
	name := "all"
	if r.URL.Query().Get("day") == "today" {
		f.From, f.To, name = start, start.Add(day), now.Format(time.DateOnly)
	}
	// Read before anything is sent, so that a failure can still be answered as one.
	page, err := a.Store.Payments(r.Context(), b, f, csvPage)
	if err != nil {
		return nil, err
	}
	if err := a.Store.Exported(r.Context(), b); err != nil {
		return nil, err
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="pesacast-payments-%s.csv"`, name))
	control := http.NewResponseController(w)
	io.WriteString(w, "\uFEFF") // or Excel breaks names with accents
	c := csv.NewWriter(w)
	c.UseCRLF = true
	c.Write([]string{"Date", "Time", "M-PESA code", "Name", "Type", "In", "Out", "Fee", "Balance", "Currency", "Number", "Account", "Moved"})
	for {
		control.SetWriteDeadline(time.Now().Add(writeTime))
		for _, p := range page {
			c.Write(row(p))
		}
		if c.Flush(); c.Error() != nil {
			return written{}, nil // they stopped the download
		}
		if len(page) < csvPage {
			return written{}, nil
		}
		f.Before = page[len(page)-1].ID
		if page, err = a.Store.Payments(r.Context(), b, f, csvPage); err != nil {
			a.Log.Error("an export stopped halfway", "error", err)
			panic(http.ErrAbortHandler) // so that the browser says it failed, and does not keep half a file
		}
	}
}

func row(p store.StoredPayment) []string {
	at := p.Time.In(payment.Nairobi)
	var in, out, moved string
	switch amount := money(&p.Amount); {
	case p.Direction == payment.Received:
		in = amount
	case payment.Moved(p.Direction):
		moved = amount // or adding up a column would count it twice
	default:
		out = amount
	}
	return []string{at.Format(time.DateOnly), at.Format(time.TimeOnly), harmless(p.Ref), harmless(p.Party), harmless(inWords(p.Direction)),
		in, out, money(p.Cost), money(p.Balance), harmless(p.Currency), harmless(p.NumberName), harmless(inWords(p.Account)), moved}
}

// inWords is what the pages call it. Directions that were always one word stay as they were.
func inWords(raw string) string {
	switch raw {
	case payment.Till:
		return "Till"
	case payment.MPESA:
		return "M-PESA"
	case "deposited":
		return "cash deposited"
	case "reversed":
		return "payment reversed"
	case "settlement_in":
		return "settlement in"
	case "settlement_out":
		return "settled to head office"
	}
	return raw
}

func money(cents *int64) string {
	if cents == nil {
		return ""
	}
	sign, n := "", *cents
	if n < 0 {
		sign, n = "-", -n
	}
	return fmt.Sprintf("%s%d.%02d", sign, n/100, n%100)
}

// harmless stops a spreadsheet from running a cell as a formula. Names come from strangers.
func harmless(cell string) string {
	if t := strings.TrimLeft(cell, " \t\r\n"); t != "" && strings.ContainsAny(t[:1], "=+-@") || cell != "" && strings.ContainsAny(cell[:1], "\t\r\n") {
		return "'" + cell
	}
	return cell
}

// live tells a page that something changed, until the page leaves or its person is signed out.
func (a *admin) live(w http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	changed, stop := a.Store.Watch(b)
	defer stop()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no") // or nginx holds it back
	control := http.NewResponseController(w)
	send := func(text string) bool {
		control.SetWriteDeadline(time.Now().Add(writeTime))
		_, err := io.WriteString(w, text)
		return err == nil && control.Flush() == nil
	}
	beat := time.NewTicker(liveBeat)
	defer beat.Stop()
	ok := send("retry: 2000\n\n")
	for ok {
		select {
		case <-changed:
			if ok = send("event: changed\ndata: 1\n\n"); ok {
				select {
				case <-time.After(livePause):
				case <-r.Context().Done():
				case <-a.Stopping:
				}
			}
		case <-beat.C:
			_, err := a.who(r)
			ok = err == nil && send(": still here\n\n")
		case <-r.Context().Done():
			return written{}, nil
		case <-a.Stopping:
			return written{}, nil
		}
	}
	return written{}, nil
}
