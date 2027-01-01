package api

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/davidamunga/pesacast/server/internal/auth"
	"github.com/davidamunga/pesacast/server/internal/store"
)

// Browsers keep a __Host- cookie only if it came over HTTPS from this exact address.
const (
	sessionCookie = "__Host-pesacast"
	browserCookie = "__Host-pesacast-browser"
	browserLasts  = 400 * 24 * time.Hour // the most a browser allows
)

const maxForm = 64 << 10

// admin answers under /api, for the web admin only. docs/openapi/pesacast-server.yaml describes it,
// and the tests check every answer against that file.
type admin struct {
	Options
	from *visitors

	// Wrong passwords count against the network they come from and the account they are for. An
	// account is never locked: a browser that signed in to it before has its own tries.
	byNetwork, byAccount, byBrowser auth.Limit
	byCode                          auth.Limit // and wrong codes against the person

	confirmed   confirmations // with a password
	withPasskey confirmations
	spent       confirmations // answers of passkeys, each of which works once

	tests auth.Limit // of each webhook and of our own email and SMS, so that this server cannot be used to flood another
}

// A handler returns what to send as JSON, nil for an empty 204, or written.
type handler func(w http.ResponseWriter, r *http.Request) (any, error)

func (a *admin) routes() map[string]handler {
	return map[string]handler{
		"GET /api/session":                 a.session,
		"POST /api/session":                a.signIn,
		"DELETE /api/session":              a.signOut,
		"POST /api/session/passkey":        a.askPasskey,
		"POST /api/session/passkey/finish": a.signInPasskey,
		"POST /api/setup/check":            a.checkSetup,
		"POST /api/setup":                  a.setUp,
		"POST /api/reset/check":            a.checkReset,
		"POST /api/reset":                  a.reset,
		"POST /api/join/check":             a.checkJoin,
		"POST /api/join":                   a.join,
		"GET /api/businesses":              a.needsSelf(seePayments, a.businesses),
		"POST /api/businesses":             a.needs(runServer, a.addBusiness),

		"PATCH /api/account":                   a.self(a.rename),
		"POST /api/account/email":              a.self(a.changeEmail),
		"POST /api/account/password":           a.self(a.changePassword),
		"GET /api/account/devices":             a.self(a.devices),
		"DELETE /api/account/devices":          a.self(a.signOutOthers),
		"DELETE /api/account/devices/{device}": a.self(a.signOutDevice),

		"GET /api/account/sign-in":                    a.self(a.signInWith),
		"POST /api/account/two-step":                  a.self(a.startTwoStep),
		"POST /api/account/two-step/finish":           a.self(a.finishTwoStep),
		"POST /api/account/two-step/codes":            a.self(a.newRecoveryCodes),
		"POST /api/account/two-step/off":              a.self(a.turnTwoStepOff),
		"POST /api/account/passkeys":                  a.self(a.addPasskey),
		"POST /api/account/passkeys/finish":           a.self(a.addedPasskey),
		"POST /api/account/passkeys/{passkey}/remove": a.self(a.removePasskey),

		"POST /api/account/confirm":                a.self(a.confirmYou),
		"POST /api/account/confirm/passkey":        a.self(a.askYourPasskey),
		"POST /api/account/confirm/passkey/finish": a.self(a.confirmPasskey),
		"GET /api/activity":                        a.needs(runServer, a.activity),
		"GET /api/settings":                        a.needs(runServer, a.settings),
		"POST /api/settings/address":               a.needsSelf(runServer, a.changeAddress),
		"POST /api/settings/sign-ins":              a.needsSelf(runServer, a.changeSignIns),
		"POST /api/settings/second-step":           a.needsSelf(runServer, a.needSecond),
		"POST /api/settings/updates":               a.needs(runServer, a.changeUpdates),
		"POST /api/settings/updates/check":         a.needs(runServer, a.checkUpdates),
		"GET /api/settings/messages":               a.needs(runServer, a.messages),
		"POST /api/settings/email":                 a.needsSelf(runServer, a.setEmail),
		"DELETE /api/settings/email":               a.needs(runServer, a.removeEmail),
		"POST /api/settings/email/test":            a.needsSelf(runServer, a.tryEmail),
		"POST /api/settings/sms":                   a.needsSelf(runServer, a.setSMS),
		"DELETE /api/settings/sms":                 a.needs(runServer, a.removeSMS),
		"POST /api/settings/sms/test":              a.needs(runServer, a.trySMS),
		"POST /api/settings/sms/limit":             a.needs(runServer, a.changeSMSLimit),
		"POST /api/backups":                        a.needs(runServer, a.backUp),
		"GET /api/backups/{backup}":                a.needsSelf(runServer, a.download),

		"GET /api/people":                       a.needs(runServer, a.people),
		"PATCH /api/people/{person}":            a.needsSelf(runServer, a.changePerson),
		"DELETE /api/people/{person}":           a.needsSelf(runServer, a.removePerson),
		"POST /api/people/{person}/reset":       a.needsSelf(runServer, a.makeResetLink),
		"POST /api/people/{person}/second-step": a.needsSelf(runServer, a.resetSecond),
		"DELETE /api/people/{person}/devices":   a.needs(runServer, a.signOutPerson),
		"POST /api/invites":                     a.needsSelf(runServer, a.invite),
		"DELETE /api/invites/{invite}":          a.needs(runServer, a.removeInvite),

		"PATCH /api/businesses/{business}":                         a.of(runBusiness, a.renameBusiness),
		"POST /api/businesses/{business}/sms-sender":               a.of(runServer, a.changeSMSSender),
		"POST /api/businesses/{business}/color":                    a.of(runBusiness, a.changeColor),
		"GET /api/businesses/{business}/logo":                      a.of(seePayments, a.logo),
		"POST /api/businesses/{business}/logo":                     a.of(runBusiness, a.changeLogo),
		"DELETE /api/businesses/{business}/logo":                   a.of(runBusiness, a.removeLogo),
		"POST /api/businesses/{business}/numbers":                  a.of(runBusiness, a.addNumber),
		"GET /api/businesses/{business}/numbers/{number}":          a.ofView(seePayments, a.number),
		"PATCH /api/businesses/{business}/numbers/{number}":        a.ofView(runNumbers, a.changeNumber),
		"DELETE /api/businesses/{business}/numbers/{number}":       a.of(runServer, a.removeNumber),
		"POST /api/businesses/{business}/numbers/{number}/replace": a.ofView(runNumbers, a.replacePhone),

		"GET /api/businesses/{business}/numbers":            a.ofView(seePayments, a.numbers),
		"GET /api/businesses/{business}/totals":             a.ofView(seeFigures, a.totals),
		"GET /api/businesses/{business}/live":               a.ofSelf(seePayments, a.live),
		"GET /api/businesses/{business}/payments":           a.ofView(seePayments, a.payments),
		"GET /api/businesses/{business}/payments.csv":       a.ofView(seeFigures, a.export),
		"POST /api/businesses/{business}/payments/search":   a.ofView(seePayments, a.search),
		"GET /api/businesses/{business}/payments/{payment}": a.ofView(seePayments, a.payment),

		"GET /api/businesses/{business}/integrations":                   a.of(runServer, a.integrations),
		"POST /api/businesses/{business}/keys":                          a.ofSelf(runServer, a.addKey),
		"DELETE /api/businesses/{business}/keys/{key}":                  a.of(runServer, a.removeKey),
		"POST /api/businesses/{business}/webhooks":                      a.ofSelf(runServer, a.addWebhook),
		"GET /api/businesses/{business}/webhooks/{webhook}":             a.of(runServer, a.webhook),
		"PATCH /api/businesses/{business}/webhooks/{webhook}":           a.ofSelf(runServer, a.changeWebhook),
		"DELETE /api/businesses/{business}/webhooks/{webhook}":          a.of(runServer, a.removeWebhook),
		"POST /api/businesses/{business}/webhooks/{webhook}/secret":     a.ofSelf(runServer, a.replaceSecret),
		"POST /api/businesses/{business}/webhooks/{webhook}/start":      a.of(runServer, a.startWebhook),
		"POST /api/businesses/{business}/webhooks/{webhook}/pause":      a.of(runServer, a.pauseWebhook),
		"GET /api/businesses/{business}/webhooks/{webhook}/deliveries":  a.of(runServer, a.deliveries),
		"POST /api/businesses/{business}/webhooks/{webhook}/send-again": a.of(runServer, a.sendAgain),
		"GET /api/businesses/{business}/alerts":                         a.of(runServer, a.alerts),
		"POST /api/businesses/{business}/alerts":                        a.of(runServer, a.addAlert),
		"POST /api/businesses/{business}/alerts/try":                    a.of(runServer, a.tryAlert),
		"GET /api/businesses/{business}/alerts/{alert}":                 a.of(runServer, a.alert),
		"PATCH /api/businesses/{business}/alerts/{alert}":               a.of(runServer, a.changeAlert),
		"DELETE /api/businesses/{business}/alerts/{alert}":              a.of(runServer, a.removeAlert),
		"POST /api/businesses/{business}/alerts/{alert}/start":          a.of(runServer, a.startAlert),
		"POST /api/businesses/{business}/alerts/{alert}/pause":          a.of(runServer, a.pauseAlert),
		"GET /api/businesses/{business}/alerts/{alert}/results":         a.of(runServer, a.alertResults),
		"POST /api/businesses/{business}/recipients":                    a.ofSelf(runServer, a.addRecipients),
		"DELETE /api/businesses/{business}/recipients/{recipient}":      a.of(runServer, a.removeRecipient),
		"POST /api/businesses/{business}/recipients/{recipient}/test":   a.of(runServer, a.testRecipient),
	}
}

func newAdmin(o Options, from *visitors) (http.Handler, error) {
	a := &admin{Options: o, from: from,
		byNetwork: auth.Limit{Burst: 20, Every: 30 * time.Second},
		byAccount: auth.Limit{Burst: 10, Every: time.Minute},
		byBrowser: auth.Limit{Burst: 10, Every: 30 * time.Second},
		byCode:    auth.Limit{Burst: 10, Every: 5 * time.Minute}, // a million codes, of which three work
		tests:     auth.Limit{Burst: 10, Every: 10 * time.Second},
	}
	mux := http.NewServeMux()
	for pattern, h := range a.routes() {
		mux.HandleFunc(pattern, a.answer(h))
	}
	mux.HandleFunc("/api/", a.answer(func(http.ResponseWriter, *http.Request) (any, error) {
		return nil, errNoSuch
	}))
	// Other websites must not be able to use someone's session.
	sameSite := http.NewCrossOriginProtection()
	if o.PublicURL != "" {
		if err := sameSite.AddTrustedOrigin(o.PublicURL); err != nil {
			return nil, err
		}
	}
	sameSite.SetDenyHandler(a.answer(func(http.ResponseWriter, *http.Request) (any, error) {
		return nil, &refusal{Status: http.StatusForbidden, Code: "other_site", Message: "This request came from another website."}
	}))
	return sameSite.Handler(withPattern(mux)), nil
}

// withPattern lets the log show the route that matched in here, not only "/api/".
func withPattern(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, r.Pattern = mux.Handler(r)
		mux.ServeHTTP(w, r)
	})
}

// refusal is an answer that the admin shows to its user.
type refusal struct {
	Status  int           `json:"-"`
	Wait    time.Duration `json:"-"`
	Code    string        `json:"code"`
	Field   string        `json:"field,omitempty"` // what to correct
	Message string        `json:"message"`
}

func (r *refusal) Error() string { return r.Code }

var (
	errSignedOut = &refusal{Status: http.StatusUnauthorized, Code: "signed_out", Message: "Sign in to continue."}
	errWrong     = &refusal{Status: http.StatusUnauthorized, Code: "wrong_password", Message: "The email or password is wrong."}
	errLinkEnded = &refusal{Status: http.StatusGone, Code: "link_ended", Message: "This link or code has expired."}
	errIsSetUp   = &refusal{Status: http.StatusConflict, Code: "already_set_up", Message: "PesaCast is already set up. Sign in instead."}
	errLastOwner = &refusal{Status: http.StatusConflict, Code: "last_owner", Message: "There must be at least one owner. Make someone else an owner first."}
	errBusy      = &refusal{Status: http.StatusServiceUnavailable, Code: "busy", Message: "The server is busy. Try again in a moment.", Wait: 5 * time.Second}
	errFailed    = &refusal{Status: http.StatusServiceUnavailable, Code: "failed", Message: "The server could not do this. Try again."}
	errNotJSON   = &refusal{Status: http.StatusBadRequest, Code: "bad_request", Message: "The request could not be read."}
)

func (a *admin) answer(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		body, err := h(w, r)
		status := http.StatusOK
		if _, done := body.(written); done {
			return
		}
		if err != nil {
			no := a.explain(err)
			if no.Wait > 0 {
				retryAfter(w, no.Wait)
			}
			status, body = no.Status, no
		} else if body == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(body)
	}
}

func (a *admin) explain(err error) *refusal {
	var no *refusal
	switch {
	case errors.As(err, &no):
		return no
	case errors.Is(err, store.ErrNotFound):
		return errNoSuch
	case errors.Is(err, store.ErrLinkEnded):
		return errLinkEnded
	case errors.Is(err, store.ErrNotOwner):
		return errNotAllowed
	case errors.Is(err, store.ErrStillNeeded):
		return errStillNeeded
	case errors.Is(err, store.ErrLastOwner):
		return errLastOwner
	case errors.Is(err, store.ErrAlreadySetUp):
		return errIsSetUp
	case errors.Is(err, auth.ErrBusy):
		return errBusy
	}
	a.Log.Error("a request failed", "error", err)
	return errFailed
}

func retryAfter(w http.ResponseWriter, wait time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
}

func read(w http.ResponseWriter, r *http.Request, into any) error {
	return readUpTo(w, r, into, maxForm)
}

func readUpTo(w http.ResponseWriter, r *http.Request, into any, max int64) error {
	// A web form on another site cannot send this type.
	if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
		return errNotJSON
	}
	http.NewResponseController(w).SetReadDeadline(time.Now().Add(30 * time.Second))
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, max))
	if err != nil || json.Unmarshal(b, into) != nil {
		return errNotJSON
	}
	return nil
}

func invalid(field, message string) *refusal {
	return &refusal{Status: http.StatusUnprocessableEntity, Code: "invalid", Field: field, Message: message}
}

func tooSoon(wait time.Duration) error {
	return &refusal{Status: http.StatusTooManyRequests, Code: "slow_down", Wait: wait, Message: "Too many tries. Wait a moment, then try again."}
}

type person struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

type session struct {
	State      string  `json:"state"` // setup, signed_out or signed_in
	Person     *person `json:"person,omitempty"`
	TwoStep    bool    `json:"two_step,omitempty"`     // forms that ask for the password also need a code
	Passkey    bool    `json:"passkey,omitempty"`      // or a passkey instead of both
	MustSetUp  bool    `json:"must_set_up,omitempty"`  // one of them, before anything else
	PasskeysAt string  `json:"passkeys_at,omitempty"`  // the only address where they work, or empty
	Shared     int     `json:"shared_hours,omitempty"` // how long a sign-in on a shared device would last
}

func (a *admin) signedIn(r *http.Request, p store.Person) (any, error) {
	s, err := a.second(r, p)
	if err != nil {
		return nil, err
	}
	at, _, err := a.passkeysAt(r)
	return session{State: "signed_in", Person: &person{p.ID, p.Name, p.Email, p.Role}, TwoStep: s.App, Passkey: s.Passkeys > 0, MustSetUp: s.Needed && !s.Has(), PasskeysAt: at}, err
}

// welcome answers a sign-in that worked. The cookie stays for the longest that an owner can choose,
// because the server ends the sign-in itself.
func (a *admin) welcome(w http.ResponseWriter, r *http.Request, p store.Person, token string, shared bool) (any, error) {
	lasts := store.SessionLasts
	if shared {
		lasts = store.SharedLasts
	}
	a.keep(w, p, token, lasts)
	a.Log.Info("signed in", "person", p.ID)
	return a.signedIn(r, p)
}

// who returns the person signed in, or errSignedOut. A sign-in with only a password ends when an owner
// asks for more, and the person has it: it may be someone else's. Without it, they can still add it.
func (a *admin) who(r *http.Request) (store.Person, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return store.Person{}, errSignedOut
	}
	p, err := a.Store.PersonBySession(r.Context(), c.Value, a.Now())
	if errors.Is(err, store.ErrNotFound) {
		return p, errSignedOut
	}
	if err != nil || !ruled(p) {
		return p, err
	}
	s, err := a.second(r, p)
	if err != nil || !s.Needed || !s.Has() {
		return p, err
	}
	used, err := a.Store.UsedSecond(r.Context(), c.Value)
	if errors.Is(err, store.ErrNotFound) || err == nil && !used {
		return store.Person{}, errSignedOut
	}
	return p, err
}

func (a *admin) session(_ http.ResponseWriter, r *http.Request) (any, error) {
	p, err := a.who(r)
	if err == nil {
		return a.signedIn(r, p)
	}
	if !errors.Is(err, errSignedOut) {
		return nil, err
	}
	ready, err := a.Store.IsSetUp(r.Context())
	if err != nil {
		return nil, err
	}
	if !ready {
		return session{State: "setup"}, nil
	}
	at, _, err := a.passkeysAt(r)
	if err != nil {
		return nil, err
	}
	lasts, err := a.Store.SignIns(r.Context())
	return session{State: "signed_out", PasskeysAt: at, Shared: lasts.SharedHours}, err
}

func (a *admin) signIn(w http.ResponseWriter, r *http.Request) (any, error) {
	var form struct {
		Email, Password string
		Code            string `json:"two_step"`
		Shared          bool
	}
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	email := cleanEmail(form.Email)
	if len(email) > maxEmail || form.Password == "" {
		return nil, errWrong
	}
	p, hash, err := a.Store.PersonByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}

	// The try is paid for first, so that many at once cannot slip through.
	giveBack, err := a.pay(r, email, p.ID)
	if err != nil {
		return nil, err
	}
	ok, err := auth.Matches(r.Context(), form.Password, hash)
	if err != nil {
		giveBack()
		return nil, err
	}
	if !ok {
		a.Log.Warn("a sign-in was refused", "person", p.ID)
		a.wrongPassword(r, p)
		return nil, errWrong
	}
	giveBack()
	s, err := a.second(r, p)
	switch {
	case err != nil:
		return nil, err
	case s.App:
		if err := a.useCode(r, p, form.Code); err != nil {
			return nil, err
		}
	case s.Needed && s.Passkeys > 0:
		return nil, errPasskeyNeeded
	}
	token, err := a.Store.StartSession(r.Context(), p.ID, hash, deviceName(r), form.Shared, s.App, a.Now())
	if errors.Is(err, store.ErrNotFound) {
		return nil, errWrong // the password was changed a moment ago
	}
	if err != nil {
		return nil, err
	}
	return a.welcome(w, r, p, token, form.Shared)
}

// pay takes one try. personID is empty if nobody has this email, which must not change the answer.
func (a *admin) pay(r *http.Request, email, personID string) (giveBack func(), err error) {
	now := a.Now()
	if c, err := r.Cookie(browserCookie); err == nil && personID != "" && a.Store.IsBrowserMark(personID, c.Value) {
		if wait := a.byBrowser.Take(personID, now); wait > 0 {
			return nil, tooSoon(wait)
		}
		return func() { a.byBrowser.GiveBack(personID) }, nil
	}
	network, _ := a.from.address(r)
	if wait := a.byNetwork.Take(network, now); wait > 0 {
		return nil, tooSoon(wait)
	}
	if wait := a.byAccount.Take(email, now); wait > 0 {
		a.byNetwork.GiveBack(network)
		return nil, tooSoon(wait)
	}
	return func() { a.byNetwork.GiveBack(network); a.byAccount.GiveBack(email) }, nil
}

func (a *admin) keep(w http.ResponseWriter, p store.Person, token string, lasts time.Duration) {
	setCookie(w, sessionCookie, token, lasts)
	setCookie(w, browserCookie, a.Store.BrowserMark(p.ID), browserLasts)
}

func setCookie(w http.ResponseWriter, name, value string, lasts time.Duration) {
	c := &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: int(lasts.Seconds()),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode}
	if value == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

func (a *admin) signOut(w http.ResponseWriter, r *http.Request) (any, error) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := a.Store.EndSession(r.Context(), c.Value); err != nil {
			return nil, err
		}
	}
	setCookie(w, sessionCookie, "", 0)
	return nil, nil
}

// code runs check on a one-time code. The codes are far too long to guess; the limit is on the work.
func (a *admin) code(r *http.Request, code string, check func(code string) error) error {
	network, _ := a.from.address(r)
	if wait := a.byNetwork.Take(network, a.Now()); wait > 0 {
		return tooSoon(wait)
	}
	err := check(strings.TrimSpace(code))
	if err == nil {
		a.byNetwork.GiveBack(network)
	}
	return err
}

func (a *admin) checkSetupCode(r *http.Request, code string) error {
	return a.code(r, code, func(code string) error {
		ready, err := a.Store.IsSetUp(r.Context())
		if err != nil {
			return err
		}
		if ready {
			return errIsSetUp
		}
		return a.Store.CheckSetupLink(r.Context(), code, a.Now())
	})
}

func (a *admin) checkSetup(w http.ResponseWriter, r *http.Request) (any, error) {
	var form struct{ Code string }
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	return nil, a.checkSetupCode(r, form.Code)
}

func (a *admin) setUp(w http.ResponseWriter, r *http.Request) (any, error) {
	var form struct{ Code, Name, Email, Password string }
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	// Before the password is hashed, so that strangers cannot keep the server busy with it.
	if err := a.checkSetupCode(r, form.Code); err != nil {
		return nil, err
	}
	p, hash, err := newAccount(r, form.Name, form.Email, form.Password)
	if err != nil {
		return nil, err
	}
	p, token, err := a.Store.SetUp(r.Context(), strings.TrimSpace(form.Code), p, hash, deviceName(r), a.Now())
	if err != nil {
		return nil, err
	}
	a.keep(w, p, token, store.SessionLasts)
	a.Log.Info("the server was set up", "person", p.ID)
	return a.signedIn(r, p)
}

// checkResetCode also says what the person has besides a password. A link that was made on the server
// takes that away, so then it is nothing.
func (a *admin) checkResetCode(r *http.Request, code string) (p store.Person, s store.Second, err error) {
	var onServer bool
	err = a.code(r, code, func(code string) (err error) {
		p, onServer, err = a.Store.CheckResetLink(r.Context(), code, a.Now())
		return err
	})
	if err != nil || onServer {
		return p, s, err
	}
	s, err = a.second(r, p)
	return p, s, err
}

func (a *admin) checkReset(w http.ResponseWriter, r *http.Request) (any, error) {
	var form struct{ Code string }
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	p, s, err := a.checkResetCode(r, form.Code)
	if err != nil {
		return nil, err
	}
	return map[string]any{"email": p.Email, "two_step": s.App}, nil
}

func (a *admin) reset(w http.ResponseWriter, r *http.Request) (any, error) {
	var form struct {
		Code, Password string
		TwoStep        string `json:"two_step"`
	}
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	p, s, err := a.checkResetCode(r, form.Code)
	if err != nil {
		return nil, err
	}
	hash, err := newPassword(r, form.Password, p.Email)
	if err != nil {
		return nil, err
	}
	// The link stands for the password, not for the second step.
	if s.App {
		if err := a.useCode(r, p, form.TwoStep); err != nil {
			return nil, err
		}
	}
	signIn := s.App || !s.Needed || s.Passkeys == 0
	p, token, err := a.Store.ResetPassword(r.Context(), strings.TrimSpace(form.Code), hash, deviceName(r), signIn, s.App, a.Now())
	if err != nil {
		return nil, err
	}
	a.Log.Info("a password was reset", "person", p.ID)
	if !signIn {
		return a.session(w, r)
	}
	a.keep(w, p, token, store.SessionLasts)
	return a.signedIn(r, p)
}

func newPassword(r *http.Request, password, email string) (hash string, err error) {
	if why := auth.Weak(password, email); why != "" {
		return "", invalid("password", why)
	}
	return auth.Hash(r.Context(), password)
}

type business struct {
	ID       store.BusinessID `json:"id"`
	Name     string           `json:"name"`
	Color    string           `json:"color"` // empty for PesaCast's own
	Logo     string           `json:"logo"`  // which picture it is, or empty
	Numbers  int              `json:"numbers"`
	Received *int64           `json:"received,omitempty"` // today, in M-PESA. Left out for someone who does not see totals
	Till     *int64           `json:"till,omitempty"`     // and in tills
	Manage   bool             `json:"manage"`             // whether you can change its name and look, and add numbers
}

func (a *admin) businesses(_ http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	start, _ := a.startOfDay()
	all, err := a.Store.Overviews(r.Context(), p, start)
	if err != nil {
		return nil, err
	}
	out := make([]business, len(all)) // never null in JSON
	for i, b := range all {
		out[i] = business{ID: b.ID, Name: b.Name, Color: b.Color, Logo: b.Logo, Numbers: b.Numbers, Manage: b.Whole && can(p, runBusiness)}
		if can(p, seeFigures) {
			out[i].Received, out[i].Till = &b.Received, &b.Till
		}
	}
	return out, nil
}

func (a *admin) addBusiness(w http.ResponseWriter, r *http.Request) (any, error) {
	var form struct{ Name string }
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	name := cleanName(form.Name)
	if why := badName(name); why != "" {
		return nil, invalid("name", why)
	}
	b, err := a.Store.CreateBusiness(r.Context(), name)
	if err != nil {
		return nil, err
	}
	return business{ID: b.ID, Name: b.Name, Received: new(int64), Till: new(int64), Manage: true}, nil
}

func (a *admin) renameBusiness(w http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	var form struct{ Name string }
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	name := cleanName(form.Name)
	if why := badName(name); why != "" {
		return nil, invalid("name", why)
	}
	return nil, a.Store.RenameBusiness(r.Context(), b, name)
}

const (
	maxName  = 80
	maxEmail = 254
	maxPhone = 30
)

func cleanName(s string) string { return strings.Join(strings.Fields(norm.NFC.String(s)), " ") }

func badName(s string) string {
	switch {
	case s == "":
		return "Enter a name."
	case utf8.RuneCountInString(s) > maxName:
		return "Use a shorter name."
	}
	return ""
}

func cleanEmail(s string) string { return strings.ToLower(norm.NFC.String(strings.TrimSpace(s))) }

// This only catches typing in the wrong box. Whether an email arrives is another matter.
func looksLikeEmail(s string) bool {
	name, domain, ok := strings.Cut(s, "@")
	return ok && name != "" && domain != "" && !strings.ContainsAny(s, " \t\r\n\x00") && !strings.Contains(domain, "@") && len(s) <= maxEmail
}
