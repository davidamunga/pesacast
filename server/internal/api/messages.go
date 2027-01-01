package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/davidamunga/pesacast/server/internal/deliver"
	"github.com/davidamunga/pesacast/server/internal/message"
	"github.com/davidamunga/pesacast/server/internal/payment"
	"github.com/davidamunga/pesacast/server/internal/store"
)

// Who sends our email and SMS. See ADR-0048. Settings are kept only after a test with them worked, and
// a password or key is never sent back to the page.

const (
	maxBody       = 8000
	maxSender     = 20
	mostInADay    = 100_000
	testText      = "This is a test from PesaCast."
	whereKeyGoes  = "Put {key} where the key goes."
	againForOther = "Enter it again. The saved one is only for the address you had before."
)

type emailSettings struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Security string `json:"security"` // starttls, tls or none
	Username string `json:"username"`
	FromName string `json:"from_name"`
	From     string `json:"from"`
}

type smsSettings struct {
	URL          string `json:"url"`
	SignIn       string `json:"sign_in"` // key or password
	Username     string `json:"username"`
	KeyIn        string `json:"key_in"` // header or body
	Header       string `json:"header"`
	HeaderValue  string `json:"header_value"` // with {key} in it
	Format       string `json:"format"`       // json or form
	Body         string `json:"body"`         // as it was typed
	Sender       string `json:"sender"`
	SuccessField string `json:"success_field"` // empty if any 2xx will do
	SuccessIs    string `json:"success_is"`
	Numbers      string `json:"numbers"` // plain, plus or local
	Limit        int    `json:"daily_limit"`
}

// providerState is how one that is set up is doing.
type providerState struct {
	Tested  time.Time `json:"tested_at"`
	Problem string    `json:"problem,omitempty"` // of the last test
	Status  int       `json:"status,omitempty"`
	Paused  bool      `json:"paused"` // after a restore, until a test works
	Sent    int       `json:"sent_today"`
}

func stateOf(p store.Provider) providerState {
	return providerState{p.Tested.UTC(), p.Problem, p.Status, p.Paused != "", p.Sent}
}

type emailOut struct {
	emailSettings
	providerState
}

type smsOut struct {
	smsSettings
	providerState
}

type smsSender struct {
	numberName
	Sender string `json:"sender"` // empty for the one in the settings
}

type messagesOut struct {
	Email   *emailOut   `json:"email,omitempty"`
	SMS     *smsOut     `json:"sms,omitempty"`
	Senders []smsSender `json:"senders"`
	Private bool        `json:"private_allowed"`
}

func (a *admin) mail() message.Service {
	return message.Service{Store: a.Store, AllowPrivate: a.Deliver.AllowPrivate, Now: a.Now}
}

func emailBack(s message.SMTP) emailSettings {
	out := emailSettings{Host: s.Host, Port: s.Port, Security: s.Security, Username: s.Username}
	if from, err := mail.ParseAddress(s.From); err == nil {
		out.FromName, out.From = from.Name, from.Address
	}
	return out
}

func smsBack(s message.SMSSettings, limit int) smsSettings {
	out := smsSettings{URL: s.URL, SignIn: "key", Username: s.Username, KeyIn: "body", Format: s.Format, Body: s.Typed, Sender: s.Sender, Numbers: s.Numbers, Limit: limit}
	if s.Username != "" {
		out.SignIn = "password"
	}
	for name, value := range s.Headers {
		out.KeyIn, out.Header, out.HeaderValue = "header", name, value
	}
	if s.Numbers == message.Plain {
		out.Numbers = "plain"
	}
	if s.Success != nil {
		out.SuccessField, out.SuccessIs = s.Success.Field, strings.Join(s.Success.Is, ", ")
	}
	return out
}

func (a *admin) messages(_ http.ResponseWriter, r *http.Request) (any, error) {
	out := messagesOut{Private: a.Deliver.AllowPrivate}
	if s, p, err := a.mail().Email(r.Context()); err == nil {
		out.Email = &emailOut{emailBack(s), stateOf(p)}
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	if s, p, err := a.mail().SMS(r.Context()); err == nil {
		out.SMS = &smsOut{smsBack(s, p.Limit), stateOf(p)}
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	all, err := a.Store.SMSSenders(r.Context())
	if err != nil {
		return nil, err
	}
	out.Senders = make([]smsSender, len(all))
	for i, v := range all {
		out.Senders[i] = smsSender{numberName{string(v.Business.ID), v.Business.Name}, v.Name}
	}
	return out, nil
}

// tried is how one message went.
type tried struct {
	OK      bool   `json:"ok"`
	Problem string `json:"problem,omitempty"`
	Status  int    `json:"status,omitempty"`
	Request string `json:"request,omitempty"` // of an SMS that failed, without the key
}

func triedOut(r message.Result) tried { return tried{OK: r.OK, Problem: r.Problem, Status: r.Status} }

var errLimit = &refusal{Status: http.StatusConflict, Code: "limit", Message: "As many SMS as you allow went out today. Raise the limit, or wait until tomorrow."}

func (a *admin) logTest(kind string, r message.Result) {
	if r.OK {
		a.Log.Info("a provider passed its test", "setting", kind, "status", r.Status)
		return
	}
	a.Log.Warn("a provider did not pass its test", "setting", kind, "problem", r.Problem, "status", r.Status)
}

func (f emailSettings) smtp(password string, old message.SMTP, allowPrivate bool) (message.SMTP, error) {
	f.Host, f.Username = strings.TrimSpace(f.Host), strings.TrimSpace(f.Username)
	f.FromName, f.From = cleanName(f.FromName), strings.TrimSpace(f.From)
	s := message.SMTP{Host: f.Host, Port: f.Port, Security: f.Security, Username: f.Username, Password: password, AllowPrivate: allowPrivate}
	switch {
	case f.Host == "" || strings.ContainsAny(f.Host, " /@:"):
		return s, invalid("host", "Enter only the name of the server, like smtp.example.com.")
	case f.Port < 1 || f.Port > 65535:
		return s, invalid("port", "Enter a port from 1 to 65535.")
	case f.Security != message.StartTLS && f.Security != message.TLS && !(f.Security == message.NoTLS && allowPrivate):
		return s, invalid("security", "Choose how the connection is encrypted.")
	case f.Security == message.NoTLS && (f.Username != "" || password != ""):
		return s, invalid("username", "Leave the username and password empty. Without encryption they could be read on the way.")
	case f.Username == "" && password != "":
		return s, invalid("username", "Enter the username.")
	case len([]rune(f.FromName)) > maxName:
		return s, invalid("from_name", "Use a shorter name.")
	}
	if f.Username != "" && password == "" {
		if old.Password == "" {
			return s, invalid("password", "Enter the password.")
		}
		if !strings.EqualFold(old.Host, f.Host) {
			return s, invalid("password", againForOther)
		}
		s.Password = old.Password
	}
	s.From = (&mail.Address{Name: f.FromName, Address: f.From}).String()
	if back, err := mail.ParseAddress(s.From); err != nil || back.Address != f.From || !looksLikeEmail(f.From) || s.Check() != nil {
		return s, invalid("from", "Enter an email address, like pay@example.co.ke.")
	}
	return s, nil
}

func (a *admin) setEmail(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	var form struct {
		emailSettings
		Password string
		To       string
		proof
	}
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	old, _, err := a.mail().Email(r.Context())
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	s, err := form.smtp(form.Password, old, a.Deliver.AllowPrivate)
	if err != nil {
		return nil, err
	}
	to := strings.TrimSpace(form.To)
	if !looksLikeEmail(to) {
		return nil, invalid("to", "Enter an email address, like jane@example.com.")
	}
	if _, err := a.confirm(r, p, form.proof); err != nil {
		return nil, err
	}
	got, err := a.testEmail(r, s, to)
	if err != nil || !got.OK {
		return triedOut(got), err
	}
	settings, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	if err := a.Store.SetProvider(r.Context(), store.Provider{Kind: store.Email, Adapter: message.AdapterSMTP, Settings: settings}, a.Now()); err != nil {
		return nil, err
	}
	a.Log.Info("email was set up", "person", p.ID)
	return triedOut(got), nil
}

func (a *admin) testEmail(r *http.Request, s message.SMTP, to string) (message.Result, error) {
	if wait := a.tests.Take(store.Email, a.Now()); wait > 0 {
		return message.Result{}, tooSoon(wait)
	}
	got, err := a.mail().SendEmail(r.Context(), s, 0, message.Email{To: to, Subject: "Test from PesaCast", Text: testText + " Email works.\n\nThere is nothing you need to do."})
	if err == nil {
		a.logTest(store.Email, got)
	}
	return got, err
}

// tryEmail sends a test with the settings that are kept, to whoever asks.
func (a *admin) tryEmail(_ http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	s, _, err := a.mail().Email(r.Context())
	if err != nil {
		return nil, err
	}
	got, err := a.testEmail(r, s, p.Email)
	if err != nil {
		return nil, err
	}
	return triedOut(got), a.Store.TestedProvider(r.Context(), store.Email, got.Problem, got.Status, a.Now())
}

func (a *admin) removeEmail(_ http.ResponseWriter, r *http.Request) (any, error) {
	return nil, a.Store.RemoveProvider(r.Context(), store.Email)
}

func badSender(s string) bool {
	return len(s) > maxSender || strings.ContainsFunc(s, func(c rune) bool { return c < ' ' || c > '~' })
}

const senderHint = "Use at most 20 plain letters and numbers, as your provider knows it."

func badLimit(n int) error {
	if n < 1 || n > mostInADay {
		return invalid("daily_limit", "Enter how many, from 1 to 100,000.")
	}
	return nil
}

// http makes the settings for the adapter. Every mistake is said next to the field that it is in.
func (f smsSettings) http(key, password string, old message.SMSSettings, allowPrivate bool) (message.SMSSettings, error) {
	s := message.SMSSettings{Sender: cleanName(f.Sender), Typed: f.Body, HTTP: message.HTTP{URL: strings.TrimSpace(f.URL), Format: f.Format, Body: json.RawMessage(f.Body), AllowPrivate: allowPrivate}}
	no := func(field, why string) (message.SMSSettings, error) { return s, invalid(field, why) }
	if deliver.CheckURL(s.URL, allowPrivate) != nil {
		return no("url", "Enter the whole address, starting with https://.")
	}
	key = strings.TrimSpace(key)
	sameHost := strings.EqualFold(origin(s.URL), origin(old.URL))
	switch f.SignIn {
	case "key":
		if key == "" {
			if old.Key == "" {
				return no("key", "Enter the key.")
			}
			if !sameHost {
				return no("key", againForOther)
			}
			key = old.Key
		}
		s.Key = key
		if len(key) >= 6 && (strings.Contains(f.Body, key) || strings.Contains(f.HeaderValue, key)) {
			field := "body"
			if strings.Contains(f.HeaderValue, key) {
				field = "header_value"
			}
			return no(field, "Put {key} here instead of the key itself, so that it is not shown later.")
		}
		switch f.KeyIn {
		case "header":
			if !strings.Contains(f.HeaderValue, "{key}") {
				return no("header_value", whereKeyGoes)
			}
			s.Headers = map[string]string{strings.TrimSpace(f.Header): strings.TrimSpace(f.HeaderValue)}
		case "body":
			if !strings.Contains(f.Body, "{key}") {
				return no("body", whereKeyGoes)
			}
		default:
			return no("key_in", "Choose where the key goes.")
		}
	case "password":
		s.Username, s.Password = strings.TrimSpace(f.Username), password
		if s.Username == "" || strings.Contains(s.Username, ":") {
			return no("username", "Enter the username.")
		}
		if password == "" {
			if old.Password == "" {
				return no("password", "Enter the password.")
			}
			if !sameHost {
				return no("password", againForOther)
			}
			s.Password = old.Password
		}
	default:
		return no("sign_in", "Choose how you sign in.")
	}
	switch f.Numbers {
	case "plain":
	case message.Plus, message.Local:
		s.Numbers = f.Numbers
	default:
		return no("numbers", "Choose how it writes numbers.")
	}
	if field := strings.TrimSpace(f.SuccessField); field != "" {
		s.Success = &message.Success{Field: field}
		for is := range strings.SplitSeq(f.SuccessIs, ",") {
			if is = strings.TrimSpace(is); is != "" {
				s.Success.Is = append(s.Success.Is, is)
			}
		}
		if len(s.Success.Is) == 0 {
			return no("success_is", "Enter what it answers when it accepts a message.")
		}
	}
	var body map[string]any
	switch {
	case len(f.Body) > maxBody:
		return no("body", "This is too long.")
	case json.Unmarshal(s.Body, &body) != nil || body == nil:
		return no("body", "This is not valid JSON. Check the quotes and commas, and that it is inside { and }.")
	case !strings.Contains(f.Body, "{to}"):
		return no("body", "Put {to} where the number goes.")
	case !strings.Contains(f.Body, "{text}"):
		return no("body", "Put {text} where the message goes.")
	case f.SignIn == "password" && strings.Contains(f.Body, "{key}"):
		return no("body", "There is no key to put in place of {key}.")
	case badSender(s.Sender):
		return no("sender", senderHint)
	case s.Sender == "" && s.NeedsSender():
		return no("sender", "Enter the name, or take {sender} out of what to send.")
	}
	if err := badLimit(f.Limit); err != nil {
		return s, err
	}
	var wrong *message.WrongSetting
	if errors.As(s.Check(), &wrong) {
		switch wrong.Setting {
		case "headers":
			return no("header", "This header cannot be used. The usual one is Authorization.")
		case "key":
			return no("key", "This key has letters or signs that cannot be sent. Copy it again.")
		}
		if f.Format == message.Form {
			return no("body", "For a form, every value has to be text in quotes.")
		}
		return no("body", "Your provider could not read this. Compare it with the example in its guide.")
	}
	return s, nil
}

// origin is where a key goes. One that was typed for one address is not sent to another.
func origin(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// smsNumber reads a phone number as people in Kenya write it, or any with its country.
func smsNumber(typed string) string {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return ""
	}
	digits := strings.Map(func(c rune) rune {
		switch {
		case c >= '0' && c <= '9':
			return c
		case unicode.IsSpace(c) || strings.ContainsRune("+-()", c):
			return -1
		}
		return 'x'
	}, typed)
	switch {
	case strings.Contains(digits, "x"):
		return ""
	case typed[0] == '+' && digits != "" && digits[0] != '0' && len(digits) >= 8 && len(digits) <= 15:
		return "+" + digits
	case len(digits) == 12 && strings.HasPrefix(digits, "254"):
		return "+" + digits
	case len(digits) == 10 && digits[0] == '0':
		return "+254" + digits[1:]
	}
	return ""
}

var errSMSTo = invalid("to", "Enter a mobile number, like 0712 345 678.")

func (a *admin) setSMS(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	var form struct {
		smsSettings
		Key      string
		Password string
		To       string
		proof
	}
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	old, _, err := a.mail().SMS(r.Context())
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	s, err := form.http(form.Key, form.Password, old, a.Deliver.AllowPrivate)
	if err != nil {
		return nil, err
	}
	to := smsNumber(form.To)
	if to == "" {
		return nil, errSMSTo
	}
	if _, err := a.confirm(r, p, form.proof); err != nil {
		return nil, err
	}
	got, err := a.testSMS(r, s, form.Limit, to, s.Sender)
	if errors.Is(err, store.ErrLimit) {
		return nil, invalid("daily_limit", "This many went out today already. Enter more to send the test.")
	}
	if err != nil || !got.OK {
		return got, err
	}
	settings, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	if err := a.Store.SetProvider(r.Context(), store.Provider{Kind: store.SMS, Adapter: message.AdapterHTTP, Settings: settings, Limit: form.Limit}, a.Now()); err != nil {
		return nil, err
	}
	a.Log.Info("SMS was set up", "person", p.ID)
	return got, nil
}

func (a *admin) testSMS(r *http.Request, s message.SMSSettings, limit int, to, sender string) (tried, error) {
	if wait := a.tests.Take(store.SMS, a.Now()); wait > 0 {
		return tried{}, tooSoon(wait)
	}
	m := message.SMS{To: to, Text: testText, Sender: sender}
	got, err := a.mail().SendSMS(r.Context(), s, limit, m)
	if err != nil {
		return tried{}, err
	}
	a.logTest(store.SMS, got)
	out := triedOut(got)
	if !got.OK {
		out.Request = s.Show(m)
	}
	return out, nil
}

// trySMS sends a test with the settings that are kept, as one of the businesses.
func (a *admin) trySMS(w http.ResponseWriter, r *http.Request) (any, error) {
	var form struct {
		To       string
		Business store.BusinessID
	}
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	to := smsNumber(form.To)
	if to == "" {
		return nil, errSMSTo
	}
	s, p, err := a.mail().SMS(r.Context())
	if err != nil {
		return nil, err
	}
	sender := s.Sender
	if form.Business != "" {
		all, err := a.Store.SMSSenders(r.Context())
		if err != nil {
			return nil, err
		}
		known := false
		for _, v := range all {
			if v.Business.ID == form.Business {
				known = true
				if v.Name != "" {
					sender = v.Name
				}
			}
		}
		if !known {
			return nil, store.ErrNotFound
		}
	}
	got, err := a.testSMS(r, s, p.Limit, to, sender)
	if errors.Is(err, store.ErrLimit) {
		return nil, errLimit
	}
	if err != nil {
		return nil, err
	}
	return got, a.Store.TestedProvider(r.Context(), store.SMS, got.Problem, got.Status, a.Now())
}

func (a *admin) removeSMS(_ http.ResponseWriter, r *http.Request) (any, error) {
	return nil, a.Store.RemoveProvider(r.Context(), store.SMS)
}

func (a *admin) changeSMSLimit(w http.ResponseWriter, r *http.Request) (any, error) {
	var form struct {
		Limit int `json:"daily_limit"`
	}
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	if err := badLimit(form.Limit); err != nil {
		return nil, err
	}
	return nil, a.Store.SetSMSLimit(r.Context(), form.Limit)
}

func (a *admin) changeSMSSender(w http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	var form struct{ Sender string }
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	sender := cleanName(form.Sender)
	if badSender(sender) {
		return nil, invalid("sender", senderHint)
	}
	return nil, a.Store.SetSMSSender(r.Context(), b, sender)
}

// canEmailInvites refuses an invite by email that could not go out, before it is made.
func (a *admin) canEmailInvites(r *http.Request, to, address string) (message.SMTP, error) {
	s, p, err := a.mail().Email(r.Context())
	switch {
	case errors.Is(err, store.ErrNotFound):
		return s, invalid("email", "Email is not set up on this server. Leave this empty to pass the link on yourself.")
	case err != nil:
		return s, err
	case p.Paused != "":
		return s, invalid("email", "Email is paused since a backup was put back. Send a test in Settings first, or leave this empty.")
	case address == "":
		return s, invalid("email", "This server does not know its own address, which the email needs. Add it in Settings first, or leave this empty.")
	case !looksLikeEmail(to):
		return s, invalid("email", "Enter an email address, like jane@example.com.")
	}
	return s, nil
}

func (a *admin) emailInvite(r *http.Request, s message.SMTP, by store.Person, to, code, url string) (tried, error) {
	v, err := a.Store.CheckInvite(r.Context(), code, a.Now())
	if err != nil {
		return tried{}, err
	}
	names := make([]string, len(v.Shares))
	for i, s := range v.Shares {
		names[i] = s.Name
	}
	slices.Sort(names)
	what := "to see payments of " + listed(names) + " in PesaCast"
	if v.Role == store.Owner {
		what = "to PesaCast as an owner"
	}
	first := func(name string) string { f, _, _ := strings.Cut(name, " "); return f }
	// The day by its name: "tomorrow" would be wrong for someone who reads it then.
	ends := v.Ends.In(payment.Nairobi).Format("Monday 2 January at 15:04")
	got, err := a.mail().SendEmail(r.Context(), s, 0, message.Email{
		To:      to,
		Subject: first(by.Name) + " invited you to PesaCast",
		Text: fmt.Sprintf("Hello %s,\n\n%s invited you %s. Open this link to choose your password:\n\n%s\n\nIt works once, until %s. If you didn’t expect this, you can ignore it.",
			first(v.Name), by.Name, what, url, ends),
	})
	if err != nil {
		return tried{}, err
	}
	a.Log.Info("an invite was handed to the email provider", "person", by.ID, "problem", got.Problem, "status", got.Status)
	return triedOut(got), nil
}

func listed(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " and " + names[last]
}
