package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/davidamunga/pesacast/server/internal/message"
	"github.com/davidamunga/pesacast/server/internal/store"
)

type share struct {
	numberName
	EveryNumber bool     `json:"every_number"`
	Numbers     []string `json:"numbers"` // if not every one
}

func sharesOut(all []store.Share) []share {
	out := make([]share, len(all)) // never null in JSON
	for i, v := range all {
		out[i] = share{numberName{string(v.Business), v.Name}, v.EveryNumber, append([]string{}, v.Numbers...)}
	}
	return out
}

type phone struct {
	numberName
	Business store.BusinessID `json:"business"`
}

type staff struct {
	person
	TwoStep    bool       `json:"two_step"`
	Passkeys   int        `json:"passkeys"`
	ToSetUp    bool       `json:"to_set_up"`  // an owner or manager who has only a password
	Businesses []share    `json:"businesses"` // none for an owner, who sees all
	UsedAt     *time.Time `json:"used_at,omitempty"`
	Phones     []phone    `json:"phones"`
}

func phonesOut(all []store.Phone) []phone {
	out := make([]phone, len(all))
	for i, n := range all {
		out[i] = phone{numberName{n.NumberID, n.Name}, n.Business}
	}
	return out
}

type invite struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Role       string    `json:"role"`
	Businesses []share   `json:"businesses"`
	EndsAt     time.Time `json:"ends_at"`
}

func (a *admin) people(_ http.ResponseWriter, r *http.Request) (any, error) {
	all, err := a.Store.People(r.Context(), a.Now())
	if err != nil {
		return nil, err
	}
	invites, err := a.Store.Invites(r.Context(), a.Now())
	if err != nil {
		return nil, err
	}
	again, err := a.Store.PhonesOfRemoved(r.Context())
	if err != nil {
		return nil, err
	}
	_, domain, err := a.passkeysAt(r)
	if err != nil {
		return nil, err
	}
	seconds, err := a.Store.Seconds(r.Context(), domain)
	if err != nil {
		return nil, err
	}
	needed, err := a.Store.SecondNeeded(r.Context())
	if err != nil {
		return nil, err
	}
	out := struct {
		Needed  bool     `json:"second_step_needed"` // of owners and managers
		People  []staff  `json:"people"`
		Invites []invite `json:"invites"`
		Phones  []phone  `json:"connect_again"`
	}{needed, make([]staff, len(all)), make([]invite, len(invites)), phonesOut(again)}
	for i, p := range all {
		has := seconds[p.ID]
		out.People[i] = staff{person{p.ID, p.Name, p.Email, p.Role}, has.App, has.Passkeys, ruled(p.Person) && !has.Has(), sharesOut(p.Shares), at(p.Used), phonesOut(p.Phones)}
	}
	for i, v := range invites {
		out.Invites[i] = invite{v.ID, v.Name, v.Role, sharesOut(v.Shares), v.Ends}
	}
	return out, nil
}

type accountForm struct {
	Name       string
	Role       string
	Businesses []struct {
		ID          store.BusinessID
		EveryNumber bool `json:"every_number"`
		Numbers     []string
	}
	proof
}

func (f accountForm) shares() ([]store.Share, error) {
	if len(may[f.Role]) == 0 {
		return nil, invalid("role", "Choose a role.")
	}
	if f.Role == store.Owner {
		return nil, nil
	}
	if len(f.Businesses) == 0 {
		return nil, invalid("businesses", "Choose at least one business.")
	}
	var out []store.Share
	for _, b := range f.Businesses {
		if !b.EveryNumber && len(b.Numbers) == 0 {
			return nil, invalid("numbers", "Choose at least one number.")
		}
		out = append(out, store.Share{Business: b.ID, EveryNumber: b.EveryNumber, Numbers: b.Numbers})
	}
	return out, nil
}

// link is for an owner to pass on by hand. It is shown only in this answer.
type link struct {
	Address string    `json:"address"` // as in connection
	Path    string    `json:"path"`    // what follows it, with the code after the #
	EndsAt  time.Time `json:"ends_at"`
	Emailed *tried    `json:"emailed,omitempty"` // an invite that we were asked to email
}

func (a *admin) invite(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	var form struct {
		accountForm
		Email string // or empty, to pass the link on by hand
	}
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	name := cleanName(form.Name)
	if why := badName(name); why != "" {
		return nil, invalid("name", why)
	}
	shares, err := form.shares()
	if err != nil {
		return nil, err
	}
	address, err := a.publicAddress(r)
	if err != nil {
		return nil, err
	}
	to := strings.TrimSpace(form.Email)
	var via message.SMTP
	if to != "" {
		if via, err = a.canEmailInvites(r, to, address); err != nil {
			return nil, err
		}
	}
	if _, err := a.confirm(r, p, form.proof); err != nil {
		return nil, err
	}
	_, code, ends, err := a.Store.Invite(r.Context(), name, form.Role, shares, a.Now())
	if err != nil {
		return nil, err
	}
	a.Log.Info("someone was invited", "person", p.ID)
	made := link{Address: address, Path: "/join#" + code, EndsAt: ends.UTC()}
	if to != "" {
		got, err := a.emailInvite(r, via, p, to, code, address+made.Path)
		if err != nil {
			// The invite is made, and its link is shown only now.
			a.Log.Error("could not email an invite", "error", err)
			got = tried{Problem: "failed"}
		}
		made.Emailed = &got
	}
	return made, nil
}

func (a *admin) removeInvite(_ http.ResponseWriter, r *http.Request) (any, error) {
	return nil, a.Store.RemoveInvite(r.Context(), r.PathValue("invite"))
}

func (a *admin) changePerson(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	var form accountForm
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	shares, err := form.shares()
	if err != nil {
		return nil, err
	}
	if _, err := a.confirm(r, p, form.proof); err != nil {
		return nil, err
	}
	if err := a.Store.ChangePerson(r.Context(), r.PathValue("person"), form.Role, shares); err != nil {
		return nil, err
	}
	a.Log.Info("someone's access was changed", "person", p.ID)
	return nil, nil
}

func (a *admin) makeResetLink(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	var form proof
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	address, err := a.publicAddress(r)
	if err != nil {
		return nil, err
	}
	if _, err := a.confirm(r, p, form); err != nil {
		return nil, err
	}
	now := a.Now()
	code, err := a.Store.NewResetLink(r.Context(), r.PathValue("person"), now)
	if err != nil {
		return nil, err
	}
	a.Log.Info("a reset link was made", "person", p.ID)
	return link{Address: address, Path: "/reset#" + code, EndsAt: now.Add(store.LinkLasts).UTC()}, nil
}

func (a *admin) signOutPerson(_ http.ResponseWriter, r *http.Request) (any, error) {
	return nil, a.Store.SignOutPerson(r.Context(), r.PathValue("person"))
}

func (a *admin) removePerson(_ http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	if err := a.Store.RemovePerson(r.Context(), r.PathValue("person")); err != nil {
		return nil, err
	}
	a.Log.Info("someone was removed", "person", p.ID)
	return nil, nil
}

func (a *admin) checkInviteCode(r *http.Request, code string) (v store.Invite, err error) {
	return v, a.code(r, code, func(code string) (err error) {
		v, err = a.Store.CheckInvite(r.Context(), code, a.Now())
		return err
	})
}

func (a *admin) checkJoin(w http.ResponseWriter, r *http.Request) (any, error) {
	var form struct{ Code string }
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	v, err := a.checkInviteCode(r, form.Code)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(v.Shares))
	for i, s := range v.Shares {
		names[i] = s.Name
	}
	return map[string]any{"name": v.Name, "role": v.Role, "businesses": names}, nil
}

func (a *admin) join(w http.ResponseWriter, r *http.Request) (any, error) {
	var form struct{ Code, Name, Email, Password string }
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	// Before the password is hashed, as in setUp.
	if _, err := a.checkInviteCode(r, form.Code); err != nil {
		return nil, err
	}
	p, hash, err := newAccount(r, form.Name, form.Email, form.Password)
	if err != nil {
		return nil, err
	}
	p, token, err := a.Store.Join(r.Context(), strings.TrimSpace(form.Code), p, hash, deviceName(r), a.Now())
	if errors.Is(err, store.ErrTaken) {
		return nil, errTaken
	}
	if err != nil {
		return nil, err
	}
	a.keep(w, p, token, store.SessionLasts)
	a.Log.Info("someone joined", "person", p.ID)
	return a.signedIn(r, p)
}

var errTaken = invalid("email", "Someone else signs in with this email.")

func newAccount(r *http.Request, name, email, password string) (p store.Person, hash string, err error) {
	p = store.Person{Name: cleanName(name), Email: cleanEmail(email)}
	if why := badName(p.Name); why != "" {
		return p, "", invalid("name", why)
	}
	if !looksLikeEmail(p.Email) {
		return p, "", invalid("email", "Enter an email address, like jane@example.com.")
	}
	hash, err = newPassword(r, password, p.Email)
	return p, hash, err
}
