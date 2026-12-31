package api

import (
	"context"
	"crypto/sha256"
	"net/http"
	"net/url"
	"time"

	"github.com/davidamunga/pesacast/server/internal/auth"
	"github.com/davidamunga/pesacast/server/internal/store"
)

// What someone signs in with besides a password (ADR-0042): codes from an app here, and passkeys in
// passkeys.go.

const setUpLasts = 30 * time.Minute // long enough to install an app

var (
	errCodeNeeded    = &refusal{Status: http.StatusUnauthorized, Code: "code_needed", Field: "two_step", Message: "Enter the code from your authenticator app."}
	errWrongCode     = invalid("two_step", "This code is wrong, or was used already. Wait for the next one.")
	errWrongRecovery = invalid("two_step", "This recovery code is wrong, or was used already. Try another one.")
	errPasskeyNeeded = &refusal{Status: http.StatusUnauthorized, Code: "passkey_needed", Message: "Use your passkey. A password alone is not enough here."}
	errSetUpFirst    = &refusal{Status: http.StatusForbidden, Code: "set_up_first", Message: "Owners and managers here need more than a password. Set up two-step sign-in or a passkey first."}
	errStillNeeded   = &refusal{Status: http.StatusConflict, Code: "still_needed", Message: "Owners and managers here need two-step sign-in or a passkey. Add the other one first."}
	errTooLate       = &refusal{Status: http.StatusGone, Code: "link_ended", Message: "This took too long. Start again."}
)

// second is what a person has now, and whether an owner's rule asks them for it.
func (a *admin) second(r *http.Request, p store.Person) (store.Second, error) {
	_, domain, err := a.passkeysAt(r)
	if err != nil {
		return store.Second{}, err
	}
	s, err := a.Store.Second(r.Context(), p.ID, domain)
	s.Needed = s.Needed && ruled(p)
	return s, err
}

// mustSetUp is an error for someone who must have more than a password, and does not. Until they do,
// they can use only their own account.
func (a *admin) mustSetUp(r *http.Request, p store.Person) error {
	if !ruled(p) {
		return nil
	}
	s, err := a.second(r, p)
	if err == nil && s.Needed && !s.Has() {
		return errSetUpFirst
	}
	return err
}

// proof is what a form carries to show that it is really you, and not someone at a browser that was
// left open. Both are empty after a passkey did that.
type proof struct {
	Current string
	Code    string `json:"two_step"`
}

// useCode checks a code from the app, or a recovery code, and uses it up. A person has few tries, and
// a browser they signed in with before has its own.
func (a *admin) useCode(r *http.Request, p store.Person, typed string) error {
	if typed == "" {
		return errCodeNeeded
	}
	key := p.ID
	if c, err := r.Cookie(browserCookie); err == nil && a.Store.IsBrowserMark(p.ID, c.Value) {
		key += " browser"
	}
	if wait := a.byCode.Take(key, a.Now()); wait > 0 {
		return tooSoon(wait)
	}
	ok, err := a.Store.UseCode(r.Context(), p, typed, a.Now())
	if err != nil {
		a.byCode.GiveBack(key)
		return err
	}
	if !ok {
		a.Log.Warn("a wrong code was given", "person", p.ID)
		a.noteWrong(r, func(ctx context.Context) error { return a.Store.WrongCode(ctx, p) })
		if _, recovery := auth.CleanCode(typed); recovery {
			return errWrongRecovery
		}
		return errWrongCode
	}
	a.byCode.GiveBack(key)
	return nil
}

type signInWith struct {
	TwoStep  *twoStep  `json:"two_step,omitempty"` // if it is on
	Passkeys []passkey `json:"passkeys"`
	Needed   bool      `json:"needed"` // one of the two is, because of an owner's rule
}

type twoStep struct {
	Since time.Time `json:"since"`
	Codes int       `json:"codes_left"`
}

type passkey struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Added  time.Time  `json:"added_at"`
	UsedAt *time.Time `json:"used_at,omitempty"`
	Works  bool       `json:"works"` // not after the server's address changed
}

func (a *admin) signInWith(_ http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	s, err := a.second(r, p)
	if err != nil {
		return nil, err
	}
	_, domain, err := a.passkeysAt(r)
	if err != nil {
		return nil, err
	}
	all, err := a.Store.Passkeys(r.Context(), p.ID)
	if err != nil {
		return nil, err
	}
	out := signInWith{Passkeys: make([]passkey, len(all)), Needed: s.Needed}
	if s.App {
		out.TwoStep = &twoStep{s.Since, s.Codes}
	}
	for i, k := range all {
		out.Passkeys[i] = passkey{k.ID, k.Name, k.Added, at(k.Used), k.Domain == domain}
	}
	return out, nil
}

// proven reads a form that has only the proof in it.
func (a *admin) proven(w http.ResponseWriter, r *http.Request, p store.Person) error {
	var form proof
	if err := read(w, r, &form); err != nil {
		return err
	}
	_, err := a.confirm(r, p, form)
	return err
}

// ours is what a ticket is for. Only the session that asked for it can use it.
func ours(what string, r *http.Request) string {
	h := sha256.Sum256([]byte(token(r)))
	return what + ":" + string(h[:])
}

// startTwoStep makes a secret for an app. Nothing changes until finishTwoStep.
func (a *admin) startTwoStep(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	if err := a.proven(w, r, p); err != nil {
		return nil, err
	}
	secret := auth.NewCodeSecret()
	return map[string]string{
		"secret":  secret,
		"address": auth.CodeAddress(secret, p.Email),
		"ticket":  a.Store.Ticket(ours("two-step", r), secret, a.Now().Add(setUpLasts)),
	}, nil
}

func (a *admin) finishTwoStep(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	var form struct {
		Ticket string
		Code   string `json:"two_step"`
	}
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	secret, ok := a.Store.OpenTicket(ours("two-step", r), form.Ticket, a.Now())
	if !ok {
		return nil, errTooLate
	}
	typed, _ := auth.CleanCode(form.Code)
	step := auth.CodeStep(secret, typed, 0, a.Now())
	if step == 0 {
		return nil, invalid("two_step", "This code is wrong. Check that your phone shows the right time, then enter the newest code.")
	}
	codes, err := a.Store.SetTwoStep(r.Context(), p.ID, token(r), secret, step, a.Now())
	if err != nil {
		return nil, err
	}
	a.Log.Info("two-step sign-in was set up", "person", p.ID)
	return map[string][]string{"codes": codes}, nil
}

func (a *admin) newRecoveryCodes(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	if err := a.proven(w, r, p); err != nil {
		return nil, err
	}
	codes, err := a.Store.NewRecoveryCodes(r.Context(), p.ID)
	if err != nil {
		return nil, err
	}
	a.Log.Info("recovery codes were made", "person", p.ID)
	return map[string][]string{"codes": codes}, nil
}

func (a *admin) turnTwoStepOff(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	s, err := a.second(r, p)
	if err != nil {
		return nil, err
	}
	if s.Needed && s.Passkeys == 0 {
		return nil, errStillNeeded // before it uses up a code
	}
	if err := a.proven(w, r, p); err != nil {
		return nil, err
	}
	_, domain, err := a.passkeysAt(r)
	if err != nil {
		return nil, err
	}
	if err := a.Store.TurnTwoStepOff(r.Context(), p.ID, s.Needed, domain); err != nil {
		return nil, err
	}
	a.Log.Info("two-step sign-in was turned off", "person", p.ID)
	return nil, nil
}

// resetSecond is for someone who lost their phone. Not for yourself: you can use your account.
func (a *admin) resetSecond(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	if r.PathValue("person") == p.ID {
		return nil, errNotAllowed
	}
	if err := a.proven(w, r, p); err != nil {
		return nil, err
	}
	if err := a.Store.ResetSecond(r.Context(), r.PathValue("person")); err != nil {
		return nil, err
	}
	a.Log.Info("someone's second step was reset", "person", p.ID)
	return nil, nil
}

// needSecond turns the rule for owners and managers on or off. Whoever turns it on must follow it.
func (a *admin) needSecond(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	var form struct {
		Needed *bool
		proof
	}
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	if form.Needed == nil {
		return nil, errNotJSON
	}
	if *form.Needed {
		s, err := a.second(r, p)
		if err != nil {
			return nil, err
		}
		if !s.Has() {
			return nil, &refusal{Status: http.StatusConflict, Code: "set_up_first", Message: "Set up two-step sign-in or a passkey for yourself first."}
		}
	}
	if _, err := a.confirm(r, p, form.proof); err != nil {
		return nil, err
	}
	a.Log.Info("the rule for signing in was changed", "person", p.ID)
	return nil, a.Store.SetSecondNeeded(r.Context(), *form.Needed)
}

// passkeysAt is the only address and domain where passkeys work, or empty if they cannot. A browser
// ties them to a domain, so an IP address is not enough, and the server must have been told which.
func (a *admin) passkeysAt(r *http.Request) (address, domain string, err error) {
	address, err = a.publicAddress(r)
	if err != nil || address == "" {
		return "", "", err
	}
	u, err := url.Parse(address)
	if err != nil || isIP(u.Hostname()) {
		return "", "", nil
	}
	return address, u.Hostname(), nil
}
