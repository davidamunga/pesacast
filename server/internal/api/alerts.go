package api

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/davidamunga/pesacast/server/internal/alerts"
	"github.com/davidamunga/pesacast/server/internal/payment"
	"github.com/davidamunga/pesacast/server/internal/store"
)

// Alerts send an email or SMS about some payments. See ADR-0050. A new recipient needs the password,
// because a browser left open must not send a business's payments to somebody else. What an alert does
// with the recipients that are there does not.

const (
	maxActions  = 5
	maxText     = 1000
	maxResults  = 50
	tryDays     = 30
	maxTried    = 5000 // payments that an alert is tried on
	maxExamples = 5
	testBefore  = "TEST. This is not a real payment.\n"
)

var (
	errNobody         = &refusal{Status: http.StatusConflict, Code: "no_recipient", Message: "This alert has nobody to send to. Change it and choose someone first."}
	errTooManyHere    = &refusal{Status: http.StatusConflict, Code: "too_many", Message: "There are as many as there can be. Remove one that you no longer need."}
	errNotSetUp       = &refusal{Status: http.StatusConflict, Code: "not_set_up", Message: "Set this up in Settings first."}
	errWaitsTest      = &refusal{Status: http.StatusConflict, Code: "not_set_up", Message: "A backup was put back, so nothing is sent until a test works. Send one in Settings."}
	errTooManyActions = invalid("actions", fmt.Sprintf("An alert can send to %d people. Make another alert for the rest.", maxActions))
	errEmailLimit     = &refusal{Status: http.StatusConflict, Code: "limit", Message: "As many emails as this server allows went out today. Wait until tomorrow."}
)

type recipient struct {
	ID       string     `json:"id"`
	Kind     string     `json:"kind"`
	Name     string     `json:"name"`
	Address  string     `json:"address"`
	TestedAt *time.Time `json:"tested_at,omitempty"`
}

func recipientOut(v store.Recipient) recipient {
	return recipient{v.ID, v.Kind, v.Name, v.Address, at(v.Tested)}
}

type hours struct {
	From int `json:"from"`
	To   int `json:"to"`
}

type action struct {
	Recipient string `json:"recipient"`
	Text      string `json:"text"`
}

// alertForm is an alert as an owner writes it.
type alertForm struct {
	Name      string   `json:"name"`
	Direction string   `json:"direction"` // in or out
	Account   string   `json:"account,omitempty"`
	Number    string   `json:"number,omitempty"`
	Lowest    *int64   `json:"lowest,omitempty"` // in cents
	Highest   *int64   `json:"highest,omitempty"`
	Word      string   `json:"word,omitempty"`
	Hours     *hours   `json:"hours,omitempty"`
	SMSLimit  int      `json:"sms_limit"`
	Actions   []action `json:"actions"`
}

type lastMessage struct {
	Kind    string    `json:"kind"`
	State   string    `json:"state"`
	Problem string    `json:"problem,omitempty"`
	At      time.Time `json:"at"`
}

type alert struct {
	ID string `json:"id"`
	alertForm
	Paused string       `json:"paused,omitempty"`
	Last   *lastMessage `json:"last,omitempty"`
}

const (
	moneyIn  = "in"
	moneyOut = "out"
)

func alertOut(r store.Alert) alert {
	out := alert{ID: r.ID, Paused: r.Paused, alertForm: alertForm{Name: r.Name, Direction: moneyIn, Account: r.Account, Number: r.NumberID, Lowest: r.Lowest, Highest: r.Highest,
		Word: r.Word, SMSLimit: r.SMSLimit, Actions: make([]action, len(r.Actions))}}
	if r.Out {
		out.Direction = moneyOut
	}
	if r.From != r.To {
		out.Hours = &hours{r.From, r.To}
	}
	for i, a := range r.Actions {
		out.Actions[i] = action{a.Recipient, a.Text}
	}
	if r.Last.State != "" {
		out.Last = &lastMessage{r.Last.Kind, r.Last.State, r.Last.Problem, r.Last.At}
	}
	return out
}

// channel is whether one kind of message can go out.
type channel struct {
	Ready bool `json:"ready"`
	Limit int  `json:"daily_limit"`
	Sent  int  `json:"sent_today"`
}

func (a *admin) channel(r *http.Request, kind string) (channel, error) {
	p, err := a.Store.Provider(r.Context(), kind, a.Now())
	if errors.Is(err, store.ErrNotFound) {
		return channel{}, nil
	}
	limit := p.Limit
	if kind == store.Email {
		limit = alerts.EmailLimit
	}
	return channel{err == nil && p.Paused == "", limit, p.Sent}, err
}

type alertList struct {
	Alerts     []alert     `json:"alerts"`
	Recipients []recipient `json:"recipients"`
	Email      channel     `json:"email"`
	SMS        channel     `json:"sms"`
}

func (a *admin) alerts(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	all, err := a.Store.Alerts(r.Context(), b)
	if err != nil {
		return nil, err
	}
	recipients, err := a.Store.Recipients(r.Context(), b)
	if err != nil {
		return nil, err
	}
	out := alertList{Alerts: make([]alert, len(all)), Recipients: make([]recipient, len(recipients))}
	for i, v := range all {
		out.Alerts[i] = alertOut(v)
	}
	for i, v := range recipients {
		out.Recipients[i] = recipientOut(v)
	}
	if out.Email, err = a.channel(r, store.Email); err != nil {
		return nil, err
	}
	out.SMS, err = a.channel(r, store.SMS)
	return out, err
}

// readConditions gives an alert without its name and actions.
func (a *admin) readConditions(r *http.Request, b store.BusinessID, f alertForm) (out store.Alert, err error) {
	out = store.Alert{Out: f.Direction == moneyOut, Account: f.Account, NumberID: f.Number, Lowest: f.Lowest, Highest: f.Highest, Word: cleanName(f.Word), SMSLimit: f.SMSLimit}
	switch {
	case f.Direction != moneyIn && f.Direction != moneyOut:
		return out, invalid("direction", "Choose money in or money out.")
	case f.Account != "" && f.Account != payment.MPESA && f.Account != payment.Till:
		return out, invalid("account", "Choose the till, M-PESA or both.")
	case f.Lowest != nil && *f.Lowest <= 0:
		return out, invalid("lowest", "Enter an amount above 0.")
	case f.Highest != nil && *f.Highest <= 0:
		return out, invalid("highest", "Enter an amount above 0.")
	case f.Lowest != nil && f.Highest != nil && *f.Highest < *f.Lowest:
		return out, invalid("highest", "This has to be at least the lowest amount.")
	case utf8.RuneCountInString(out.Word) > maxName:
		return out, invalid("word", "Use a shorter part of the name.")
	}
	if h := f.Hours; h != nil {
		if h.From < 0 || h.From > 23 || h.To < 0 || h.To > 23 {
			return out, invalid("hours", "Choose two hours of the day.")
		}
		if h.From == h.To {
			return out, invalid("hours", "Choose two different hours, or the whole day.")
		}
		out.From, out.To = h.From, h.To
	}
	if f.Number != "" {
		if _, err := a.Store.Number(r.Context(), b, f.Number); errors.Is(err, store.ErrNotFound) {
			return out, invalid("number", "This number was removed. Choose another.")
		} else if err != nil {
			return out, err
		}
	}
	most := mostInADay
	if sms, err := a.channel(r, store.SMS); err != nil {
		return out, err
	} else if sms.Limit > 0 {
		most = sms.Limit
	}
	if f.SMSLimit < 1 || f.SMSLimit > most {
		return out, invalid("sms_limit", fmt.Sprintf("Enter a number from 1 to %d, which is as many as the whole server may send.", most))
	}
	return out, nil
}

func (a *admin) readAlert(w http.ResponseWriter, r *http.Request, b store.BusinessID) (out store.Alert, err error) {
	var f alertForm
	if err := readUpTo(w, r, &f, maxAlertForm); err != nil {
		return out, err
	}
	name := cleanName(f.Name)
	if why := badName(name); why != "" {
		return out, invalid("name", why)
	}
	if out, err = a.readConditions(r, b, f); err != nil {
		return out, err
	}
	out.Name = name
	if len(f.Actions) == 0 {
		return out, invalid("actions", "Choose who gets a message.")
	}
	if len(f.Actions) > maxActions {
		return out, errTooManyActions
	}
	all, err := a.Store.Recipients(r.Context(), b)
	if err != nil {
		return out, err
	}
	seen := map[string]bool{}
	for i, v := range f.Actions {
		at := slices.IndexFunc(all, func(x store.Recipient) bool { return x.ID == v.Recipient })
		if at < 0 {
			return out, invalid(fmt.Sprintf("actions.%d.recipient", i), "Choose who gets this message.")
		}
		if seen[v.Recipient] {
			return out, invalid(fmt.Sprintf("actions.%d.recipient", i), all[at].Name+" gets a message from this alert already.")
		}
		seen[v.Recipient] = true
		text, why := readText(v.Text)
		if why != "" {
			return out, invalid(fmt.Sprintf("actions.%d.text", i), why)
		}
		out.Actions = append(out.Actions, store.Action{Recipient: v.Recipient, Text: text})
	}
	return out, nil
}

// readText gives the text of a message, or why it cannot be sent.
func readText(typed string) (text, why string) {
	text = strings.TrimSpace(strings.ReplaceAll(typed, "\r\n", "\n"))
	switch unknown := alerts.Unknown(text); {
	case text == "":
		return "", "Write the message."
	case utf8.RuneCountInString(text) > maxText:
		return "", fmt.Sprintf("Use at most %d characters.", maxText)
	case unknown != "":
		return "", unknown + " is not something we can fill in. Choose one from the list, or leave out the brackets."
	}
	return text, ""
}

// Five texts of a thousand letters, which JSON can write with up to twelve characters each.
const maxAlertForm = 128 << 10

// ofAlert puts words to what the store refuses.
func ofAlert(err error) error {
	switch {
	case errors.Is(err, store.ErrTooMany):
		return errTooManyHere
	case errors.Is(err, store.ErrNobody):
		return errNobody
	}
	return err
}

type newID struct {
	ID string `json:"id"`
}

func (a *admin) addAlert(w http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	v, err := a.readAlert(w, r, b)
	if err != nil {
		return nil, err
	}
	id, err := a.Store.AddAlert(r.Context(), b, v, a.Now())
	if err != nil {
		return nil, ofAlert(err)
	}
	a.Log.Info("an alert was made", "alert", id)
	return newID{id}, nil
}

func (a *admin) alert(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	v, err := a.Store.Alert(r.Context(), b, r.PathValue("alert"))
	if err != nil {
		return nil, err
	}
	return alertOut(v), nil
}

func (a *admin) changeAlert(w http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	if _, err := a.Store.Alert(r.Context(), b, r.PathValue("alert")); err != nil {
		return nil, err
	}
	v, err := a.readAlert(w, r, b)
	if err != nil {
		return nil, err
	}
	v.ID = r.PathValue("alert")
	return nil, a.Store.ChangeAlert(r.Context(), b, v)
}

func (a *admin) removeAlert(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	return nil, a.Store.RemoveAlert(r.Context(), b, r.PathValue("alert"))
}

func (a *admin) startAlert(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	return nil, ofAlert(a.Store.StartAlert(r.Context(), b, r.PathValue("alert"), a.Now()))
}

func (a *admin) pauseAlert(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	return nil, a.Store.PauseAlert(r.Context(), b, r.PathValue("alert"))
}

type alertMessage struct {
	Kind    string     `json:"kind"`
	Name    string     `json:"name"`
	Parts   int        `json:"parts"`
	State   string     `json:"state"`
	Problem string     `json:"problem,omitempty"`
	Status  int        `json:"status,omitempty"`
	TriedAt *time.Time `json:"tried_at,omitempty"`
}

type alertResult struct {
	Payment  paymentOut     `json:"payment"`
	Messages []alertMessage `json:"messages"`
}

func (a *admin) alertResults(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	all, err := a.Store.AlertResults(r.Context(), b, r.PathValue("alert"), r.URL.Query().Get("show") == "problems", maxResults)
	if err != nil {
		return nil, err
	}
	list := make([]alertResult, len(all))
	for i, v := range all {
		list[i] = alertResult{out(v.Payment), make([]alertMessage, len(v.Messages))}
		for j, m := range v.Messages {
			list[i].Messages[j] = alertMessage{m.Kind, m.Name, m.Parts, m.State, m.Problem, m.Status, at(m.Tried)}
		}
	}
	return list, nil
}

type preview struct {
	Days     int            `json:"days"`
	Partly   bool           `json:"partly"` // there were more payments than we looked at
	Matches  int            `json:"matches"`
	Examples []paymentOut   `json:"examples"`
	SMS      int            `json:"sms"`
	Emails   int            `json:"emails"`
	Busiest  int            `json:"busiest"`
	Over     int            `json:"over"`
	Actions  []previewOfOne `json:"actions"`
}

type previewOfOne struct {
	Text    string `json:"text"`
	Low     int    `json:"low"`
	High    int    `json:"high"`
	Unusual bool   `json:"unusual"`
}

func (a *admin) tryAlert(w http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	// Who gets it does not matter, so it also works for someone who is not there yet.
	var f struct {
		alertForm
		Actions []struct{ Kind, Text string } `json:"actions"` // in place of the others
	}
	if err := readUpTo(w, r, &f, maxAlertForm); err != nil {
		return nil, err
	}
	v, err := a.readConditions(r, b, f.alertForm)
	if err != nil {
		return nil, err
	}
	if len(f.Actions) > maxActions {
		return nil, errTooManyActions
	}
	kinds := make([]string, len(f.Actions))
	for i, x := range f.Actions {
		if x.Kind != store.Email && x.Kind != store.SMS {
			return nil, invalid(fmt.Sprintf("actions.%d.kind", i), "Choose email or SMS.")
		}
		text, why := readText(x.Text)
		if why != "" {
			return nil, invalid(fmt.Sprintf("actions.%d.text", i), why)
		}
		kinds[i], v.Actions = x.Kind, append(v.Actions, store.Action{Text: text})
	}
	business, err := a.Store.Business(r.Context(), b)
	if err != nil {
		return nil, err
	}
	all, err := a.Store.Payments(r.Context(), b, store.FullView(), store.Filter{In: !v.Out, Out: v.Out, Account: v.Account, NumberID: v.NumberID,
		From: a.Now().AddDate(0, 0, -tryDays)}, maxTried+1)
	if err != nil {
		return nil, err
	}
	partly := len(all) > maxTried
	t := alerts.Try(v, kinds, business.Name, all[:min(len(all), maxTried)], a.Now())
	got := preview{tryDays, partly, len(t.Fits), outAll(t.Fits[:min(len(t.Fits), maxExamples)]), t.SMS, t.Emails, t.Most, t.Over, make([]previewOfOne, len(t.Each))}
	for i, c := range t.Each {
		got.Actions[i] = previewOfOne(c)
	}
	return got, nil
}

type newIDs struct {
	IDs []string `json:"ids"`
}

// addRecipients takes all that a new alert needs at once, because a code from an app works only once.
func (a *admin) addRecipients(w http.ResponseWriter, r *http.Request, b store.BusinessID, p store.Person) (any, error) {
	var form struct {
		People []struct{ Kind, Name, Address string }
		proof
	}
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	if len(form.People) == 0 || len(form.People) > maxActions {
		return nil, invalid("people", fmt.Sprintf("Add 1 to %d people at a time.", maxActions))
	}
	all := make([]store.Recipient, len(form.People))
	for i, x := range form.People {
		v, field, why := readRecipient(x.Kind, x.Name, x.Address)
		if why != "" {
			return nil, invalid(fmt.Sprintf("people.%d.%s", i, field), why)
		}
		all[i] = v
	}
	if _, err := a.confirm(r, p, form.proof); err != nil {
		return nil, err
	}
	ids, err := a.Store.AddRecipients(r.Context(), b, all...)
	if errors.Is(err, store.ErrExists) {
		return nil, invalid(fmt.Sprintf("people.%d.address", len(ids)), "This is in your list already.")
	}
	if err != nil {
		return nil, ofAlert(err)
	}
	a.Log.Info("a recipient was added", "person", p.ID)
	return newIDs{ids}, nil
}

func readRecipient(kind, name, address string) (v store.Recipient, field, why string) {
	v = store.Recipient{Kind: kind, Name: cleanName(name)}
	if why := badName(v.Name); why != "" {
		return v, "name", why
	}
	switch kind {
	case store.Email:
		if v.Address = cleanEmail(address); !looksLikeEmail(v.Address) {
			return v, "address", "Enter an email address, like name@example.com."
		}
	case store.SMS:
		if v.Address = smsNumber(address); v.Address == "" {
			return v, "address", errSMSTo.Message
		}
	default:
		return v, "kind", "Choose email or SMS."
	}
	return v, "", ""
}

func (a *admin) removeRecipient(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	return nil, a.Store.RemoveRecipient(r.Context(), b, r.PathValue("recipient"))
}

// testRecipient sends a text with a payment that we made up.
func (a *admin) testRecipient(w http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	var form struct{ Name, Text string }
	if err := readUpTo(w, r, &form, maxAlertForm); err != nil {
		return nil, err
	}
	to, err := a.Store.Recipient(r.Context(), b, r.PathValue("recipient"))
	if err != nil {
		return nil, err
	}
	text, why := readText(form.Text)
	if why != "" {
		return nil, invalid("text", why)
	}
	name := cleanName(form.Name)
	if utf8.RuneCountInString(name) > maxName {
		return nil, invalid("name", badName(name))
	}
	business, err := a.Store.Business(r.Context(), b)
	if err != nil {
		return nil, err
	}
	if wait := a.tests.Take(to.ID, a.Now()); wait > 0 {
		return nil, tooSoon(wait)
	}
	senders, err := a.Store.SMSSenders(r.Context())
	if err != nil {
		return nil, err
	}
	m := store.Message{Recipient: to, AlertName: strings.TrimSpace("TEST " + name), Text: alerts.Fill(testBefore+text, to.Kind, business.Name, alerts.Example(a.Now()))}
	for _, s := range senders {
		if s.Business.ID == b {
			m.Sender = s.Name
		}
	}
	got, err := alerts.Send(r.Context(), a.mail(), m)
	switch {
	case errors.Is(err, store.ErrLimit) && to.Kind == store.Email:
		return nil, errEmailLimit
	case errors.Is(err, store.ErrLimit):
		return nil, errLimit
	case errors.Is(err, store.ErrNotFound):
		return nil, errNotSetUp
	case alerts.Paused(err):
		return nil, errWaitsTest
	case err != nil:
		return nil, err
	}
	a.logTest(to.Kind, got)
	if got.OK {
		return triedOut(got), a.Store.TestedRecipient(r.Context(), b, to.ID, a.Now())
	}
	return triedOut(got), nil
}
