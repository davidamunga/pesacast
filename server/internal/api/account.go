package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/davidamunga/pesacast/server/internal/auth"
	"github.com/davidamunga/pesacast/server/internal/store"
)

// self is for a route about the person who asks, whatever their role. What they change is theirs in
// the activity log.
func (a *admin) self(next func(w http.ResponseWriter, r *http.Request, p store.Person) (any, error)) handler {
	return func(w http.ResponseWriter, r *http.Request) (any, error) {
		p, err := a.who(r)
		if err != nil {
			return nil, err
		}
		return next(w, r.WithContext(store.By(r.Context(), p)), p)
	}
}

func token(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

func (a *admin) rename(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	var form struct{ Name string }
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	name := cleanName(form.Name)
	if why := badName(name); why != "" {
		return nil, invalid("name", why)
	}
	return nil, a.Store.RenamePerson(r.Context(), p.ID, name)
}

// confirm checks the current password and, with two-step sign-in, a code, so that a browser left open
// is not enough to take an account over. A passkey used a moment ago does instead. Wrong ones count
// like a wrong sign-in.
func (a *admin) confirm(r *http.Request, p store.Person, given proof) (hash string, err error) {
	_, hash, err = a.Store.PersonByEmail(r.Context(), p.Email)
	if err != nil {
		return "", err
	}
	if given == (proof{}) && a.withPasskey.has(token(r), a.Now()) {
		return hash, nil
	}
	giveBack, err := a.pay(r, p.Email, p.ID)
	if err != nil {
		return "", err
	}
	ok, err := auth.Matches(r.Context(), given.Current, hash)
	if err != nil {
		giveBack()
		return "", err
	}
	if !ok {
		a.Log.Warn("a wrong current password was given", "person", p.ID)
		a.wrongPassword(r, p)
		return "", errNotCurrent
	}
	giveBack()
	s, err := a.second(r, p)
	if err == nil && s.App {
		err = a.useCode(r, p, given.Code)
	}
	return hash, err
}

var errNotCurrent = invalid("current", "This is not your current password.")

func (a *admin) changeEmail(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	var form struct {
		Email string
		proof
	}
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	email := cleanEmail(form.Email)
	if !looksLikeEmail(email) {
		return nil, invalid("email", "Enter an email address, like jane@example.com.")
	}
	hash, err := a.confirm(r, p, form.proof)
	if err != nil {
		return nil, err
	}
	switch err := a.Store.ChangeEmail(r.Context(), p.ID, hash, email); {
	case errors.Is(err, store.ErrTaken):
		return nil, errTaken
	case errors.Is(err, store.ErrNotFound):
		return nil, errNotCurrent // changed a moment ago
	case err != nil:
		return nil, err
	}
	a.Log.Info("an email was changed", "person", p.ID)
	return nil, nil
}

func (a *admin) changePassword(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	var form struct {
		Password string
		proof
	}
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	old, err := a.confirm(r, p, form.proof)
	if err != nil {
		return nil, err
	}
	hash, err := newPassword(r, form.Password, p.Email)
	if err != nil {
		return nil, err
	}
	err = a.Store.ChangePassword(r.Context(), p.ID, old, hash, token(r))
	if errors.Is(err, store.ErrNotFound) {
		return nil, errNotCurrent
	}
	if err != nil {
		return nil, err
	}
	a.Log.Info("a password was changed", "person", p.ID)
	return nil, nil
}

type device struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	UsedAt time.Time `json:"used_at"`
	This   bool      `json:"this"`
}

func (a *admin) devices(_ http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	all, err := a.Store.Sessions(r.Context(), p.ID, token(r), a.Now())
	if err != nil {
		return nil, err
	}
	list := make([]device, len(all))
	for i, s := range all {
		list[i] = device{s.ID, s.Device, s.Used, s.This}
	}
	return list, nil
}

func (a *admin) signOutOthers(_ http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	return nil, a.Store.EndOtherSessions(r.Context(), p.ID, token(r))
}

func (a *admin) signOutDevice(_ http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	return nil, a.Store.EndSessionByID(r.Context(), p.ID, r.PathValue("device"))
}

// deviceName says what a browser calls itself, in words from this list only. The order matters: most
// browsers also claim to be Chrome or Safari.
func deviceName(r *http.Request) string {
	agent := r.UserAgent()
	pick := func(from [][2]string) string {
		for _, f := range from {
			if strings.Contains(agent, f[0]) {
				return f[1]
			}
		}
		return ""
	}
	browser := pick([][2]string{{"Edg", "Edge"}, {"OPR/", "Opera"}, {"SamsungBrowser/", "Samsung Internet"}, {"FxiOS/", "Firefox"}, {"Firefox/", "Firefox"},
		{"CriOS/", "Chrome"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"}})
	system := pick([][2]string{{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"CrOS", "Chromebook"}, {"Windows", "Windows"}, {"Macintosh", "Mac"}, {"Linux", "Linux"}})
	switch {
	case browser == "" && system == "":
		return "A browser"
	case browser == "":
		return "A browser on " + system
	case system == "":
		return browser
	}
	return browser + " on " + system
}
