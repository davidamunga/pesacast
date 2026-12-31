package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/davidamunga/pesacast/server/internal/store"
)

// Passkeys. The browser proves that it holds a key, which it uses only after a fingerprint, a face or
// a screen lock, and only at our own address. So one is enough to sign in, without a code.
//
// Each takes two requests. What must be kept between them goes to the browser in a ticket, so that
// strangers who only begin cannot fill the memory.

const passkeyLasts = 5 * time.Minute

var (
	errNoPasskeys = &refusal{Status: http.StatusConflict, Code: "no_passkeys", Message: "Passkeys need this server’s own web address, like https://pay.example.co.ke. An owner adds it in Settings."}
	errPasskey    = &refusal{Status: http.StatusUnauthorized, Code: "passkey_wrong", Message: "This passkey does not work here. Sign in with your password."}
	errPasskeyAdd = &refusal{Status: http.StatusBadRequest, Code: "passkey_wrong", Message: "This passkey could not be added. Try again."}
)

func isIP(host string) bool {
	_, err := netip.ParseAddr(host)
	return err == nil
}

// holder is a person as the webauthn package wants them.
type holder struct {
	store.Person
	keys []webauthn.Credential
}

func (h holder) WebAuthnID() []byte                         { return []byte(h.ID) }
func (h holder) WebAuthnName() string                       { return h.Email }
func (h holder) WebAuthnDisplayName() string                { return h.Name }
func (h holder) WebAuthnCredentials() []webauthn.Credential { return h.keys }

func (a *admin) webauthn(r *http.Request) (*webauthn.WebAuthn, string, error) {
	address, domain, err := a.passkeysAt(r)
	if err != nil {
		return nil, "", err
	}
	if domain == "" {
		return nil, "", errNoPasskeys
	}
	w, err := webauthn.New(&webauthn.Config{RPID: domain, RPDisplayName: "PesaCast", RPOrigins: []string{address}})
	return w, domain, err
}

// holder finds the passkeys that a person has at a domain.
func (a *admin) holder(r *http.Request, p store.Person, domain string) (holder, error) {
	all, err := a.Store.Passkeys(r.Context(), p.ID)
	h := holder{Person: p}
	for _, k := range all {
		if k.Domain != domain {
			continue
		}
		var c webauthn.Credential
		if err := json.Unmarshal([]byte(k.Credential), &c); err != nil {
			return h, err
		}
		h.keys = append(h.keys, c)
	}
	return h, err
}

// asked is what the browser needs to use or make a passkey.
type asked struct {
	Ticket  string `json:"ticket"`
	Options any    `json:"options"`
}

func (a *admin) asked(what string, s *webauthn.SessionData, options any) (any, error) {
	b, err := json.Marshal(s)
	return asked{a.Store.Ticket(what, string(b), a.Now().Add(passkeyLasts)), options}, err
}

// answered is what the browser sends back.
type answered struct {
	Ticket string
	Answer json.RawMessage
}

func (a *admin) opened(what string, form answered) (s webauthn.SessionData, err error) {
	text, ok := a.Store.OpenTicket(what, form.Ticket, a.Now())
	if !ok {
		return s, errTooLate
	}
	return s, json.Unmarshal([]byte(text), &s)
}

func credentialID(id []byte) string { return base64.RawURLEncoding.EncodeToString(id) }

func (a *admin) addPasskey(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	wa, domain, err := a.webauthn(r)
	if err != nil {
		return nil, err
	}
	if err := a.proven(w, r, p); err != nil {
		return nil, err
	}
	h, err := a.holder(r, p, domain)
	if err != nil {
		return nil, err
	}
	options, s, err := wa.BeginRegistration(h,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey: protocol.ResidentKeyRequirementRequired, UserVerification: protocol.VerificationRequired}),
		webauthn.WithExclusions(webauthn.Credentials(h.keys).CredentialDescriptors()),
		webauthn.WithConveyancePreference(protocol.PreferNoAttestation))
	if err != nil {
		return nil, err
	}
	return a.asked(ours("add-passkey", r), s, options.Response)
}

func (a *admin) addedPasskey(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	var form answered
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	wa, domain, err := a.webauthn(r)
	if err != nil {
		return nil, err
	}
	s, err := a.opened(ours("add-passkey", r), form)
	if err != nil {
		return nil, err
	}
	answer, err := protocol.ParseCredentialCreationResponseBytes(form.Answer)
	if err != nil {
		return nil, errPasskeyAdd
	}
	c, err := wa.CreateCredential(holder{Person: p}, s, answer)
	if err != nil {
		return nil, errPasskeyAdd
	}
	key := credentialID(c.ID)
	if _, _, err := a.Store.PasskeyByKey(r.Context(), key, domain); err == nil {
		return nil, errPasskeyAdd // somebody's already
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	b, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	if err := a.Store.AddPasskey(r.Context(), store.Passkey{Person: p.ID, Name: deviceName(r), Domain: domain, Key: key, Credential: string(b)}, token(r), a.Now()); err != nil {
		return nil, err
	}
	a.Log.Info("a passkey was added", "person", p.ID)
	return nil, nil
}

func (a *admin) removePasskey(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	s, err := a.second(r, p)
	if err != nil {
		return nil, err
	}
	if s.Needed && !s.App && s.Passkeys < 2 {
		return nil, errStillNeeded
	}
	if err := a.proven(w, r, p); err != nil {
		return nil, err
	}
	_, domain, err := a.passkeysAt(r)
	if err != nil {
		return nil, err
	}
	if err := a.Store.RemovePasskey(r.Context(), p.ID, r.PathValue("passkey"), s.Needed, domain); err != nil {
		return nil, err
	}
	a.Log.Info("a passkey was removed", "person", p.ID)
	return nil, nil
}

// used checks the answer of a passkey. If person is not empty, it must be one of theirs. What it
// returns still has to be saved.
func (a *admin) used(r *http.Request, what, person string, form answered) (k store.Passkey, p store.Person, err error) {
	wa, domain, err := a.webauthn(r)
	if err != nil {
		return k, p, err
	}
	network, _ := a.from.address(r)
	if wait := a.byNetwork.Take(network, a.Now()); wait > 0 {
		return k, p, tooSoon(wait)
	}
	s, err := a.opened(what, form)
	if err != nil {
		return k, p, err
	}
	answer, err := protocol.ParseCredentialRequestResponseBytes(form.Answer)
	if err != nil {
		return k, p, errPasskey
	}
	k, p, err = a.Store.PasskeyByKey(r.Context(), credentialID(answer.RawID), domain)
	if errors.Is(err, store.ErrNotFound) || err == nil && person != "" && p.ID != person {
		return k, p, errPasskey
	}
	if err != nil {
		return k, p, err
	}
	var c webauthn.Credential
	if err := json.Unmarshal([]byte(k.Credential), &c); err != nil {
		return k, p, err
	}
	h := holder{p, []webauthn.Credential{c}}
	var now *webauthn.Credential
	if person == "" {
		now, err = wa.ValidateDiscoverableLogin(func(_, id []byte) (webauthn.User, error) {
			if !bytes.Equal(id, h.WebAuthnID()) {
				return nil, store.ErrNotFound
			}
			return h, nil
		}, s, answer)
	} else {
		now, err = wa.ValidateLogin(h, s, answer)
	}
	// A copied key shows by a counter that goes back. Those that a phone shares have no counter.
	if err != nil || now.Authenticator.CloneWarning {
		a.Log.Warn("a passkey was refused", "person", p.ID)
		return k, p, errPasskey
	}
	if !a.spent.first(s.Challenge, a.Now()) {
		return k, p, errTooLate
	}
	a.byNetwork.GiveBack(network)
	b, err := json.Marshal(now)
	k.Credential = string(b)
	return k, p, err
}

const toSignIn = "sign-in"

func (a *admin) askPasskey(_ http.ResponseWriter, r *http.Request) (any, error) {
	wa, _, err := a.webauthn(r)
	if err != nil {
		return nil, err
	}
	options, s, err := wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, err
	}
	return a.asked(toSignIn, s, options.Response)
}

func (a *admin) signInPasskey(w http.ResponseWriter, r *http.Request) (any, error) {
	var form struct {
		answered
		Shared bool
	}
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	k, p, err := a.used(r, toSignIn, "", form.answered)
	if err != nil {
		return nil, err
	}
	session, err := a.Store.StartPasskeySession(r.Context(), k, deviceName(r), form.Shared, a.Now())
	if errors.Is(err, store.ErrNotFound) {
		return nil, errPasskey // removed a moment ago
	}
	if err != nil {
		return nil, err
	}
	return a.welcome(w, r, p, session, form.Shared)
}

// askYourPasskey and confirmPasskey are for the pages that ask for your password. After them, that
// can be left empty for a while.
func (a *admin) askYourPasskey(_ http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	wa, domain, err := a.webauthn(r)
	if err != nil {
		return nil, err
	}
	h, err := a.holder(r, p, domain)
	if err != nil {
		return nil, err
	}
	if len(h.keys) == 0 {
		return nil, errNoSuch
	}
	options, s, err := wa.BeginLogin(h, webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, err
	}
	return a.asked(ours("confirm", r), s, options.Response)
}

func (a *admin) confirmPasskey(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	var form answered
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	k, _, err := a.used(r, ours("confirm", r), p.ID, form)
	if err != nil {
		return nil, err
	}
	if err := a.Store.UsePasskey(r.Context(), k, token(r), a.Now()); err != nil {
		return nil, err
	}
	a.withPasskey.add(token(r), a.Now())
	return nil, nil
}
