package api

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/davidamunga/pesacast/server/internal/config"
	"github.com/davidamunga/pesacast/server/internal/store"
	"github.com/davidamunga/pesacast/server/internal/updates"
)

// confirmLasts is how long someone who just gave their password can do what needs it.
const confirmLasts = 10 * time.Minute

// confirmations remembers which sessions gave the password a moment ago. A download cannot carry a
// password itself, because the browser asks for the file by its address alone.
type confirmations struct {
	mu   sync.Mutex
	once sync.Mutex
	till map[[32]byte]time.Time
}

func (c *confirmations) add(session string, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.till == nil {
		c.till = map[[32]byte]time.Time{}
	}
	for k, till := range c.till {
		if !now.Before(till) {
			delete(c.till, k)
		}
	}
	c.till[sha256.Sum256([]byte(session))] = now.Add(confirmLasts)
}

func (c *confirmations) has(session string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return now.Before(c.till[sha256.Sum256([]byte(session))])
}

// first is true once for each, and remembers it as long.
func (c *confirmations) first(what string, now time.Time) bool {
	c.once.Lock()
	defer c.once.Unlock()
	if c.has(what, now) {
		return false
	}
	c.add(what, now)
	return true
}

var errConfirm = &refusal{Status: http.StatusForbidden, Code: "confirm", Message: "Enter your password first."}

func (a *admin) confirmYou(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	var form proof
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	if _, err := a.confirm(r, p, form); err != nil {
		return nil, err
	}
	a.confirmed.add(token(r), a.Now())
	return nil, nil
}

type settings struct {
	Version  string        `json:"version"`
	Database string        `json:"database"` // sqlite or postgres
	Address  string        `json:"address"`  // empty if the server was not told
	Fixed    bool          `json:"address_fixed"`
	Backups  []backup      `json:"backups"`
	Problem  string        `json:"backup_problem,omitempty"` // why the last try failed: no_space or failed
	Updates  newer         `json:"updates"`
	SignIns  store.SignIns `json:"sign_ins"`
	Passkeys int           `json:"passkeys"` // how many people have one that works only at this address
}

type newer struct {
	Automatic bool       `json:"automatic"`
	Latest    string     `json:"latest,omitempty"`
	Newer     bool       `json:"newer"`
	At        *time.Time `json:"checked_at,omitempty"`
	Failed    bool       `json:"failed"`
}

func (a *admin) updates(r *http.Request, f updates.Found) (newer, error) {
	on, err := a.Store.ChecksForUpdates(r.Context())
	n := newer{Automatic: on, Latest: f.Latest, Newer: f.Newer, Failed: f.Failed}
	if !f.At.IsZero() {
		n.At = &f.At
	}
	return n, err
}

func (a *admin) checkUpdates(_ http.ResponseWriter, r *http.Request) (any, error) {
	return a.updates(r, a.Updates.Look(r.Context()))
}

func (a *admin) changeUpdates(w http.ResponseWriter, r *http.Request) (any, error) {
	var form struct{ Automatic *bool }
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	if form.Automatic == nil {
		return nil, invalid("automatic", "Say whether to check.")
	}
	return nil, a.Store.SetChecksForUpdates(r.Context(), *form.Automatic)
}

// changeSignIns says how long sign-ins last. It counts at once, also for whoever asks.
func (a *admin) changeSignIns(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	var form struct {
		store.SignIns
		proof
	}
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	if !form.Valid() {
		return nil, invalid("days", "Choose 1 to 90 days, and 1 to 24 hours for shared devices.")
	}
	if _, err := a.confirm(r, p, form.proof); err != nil {
		return nil, err
	}
	if err := a.Store.SetSignIns(r.Context(), form.SignIns, a.Now()); err != nil {
		return nil, err
	}
	a.Log.Info("how long sign-ins last was changed", "person", p.ID)
	return nil, nil
}

type backup struct {
	Name string    `json:"name"`
	At   time.Time `json:"at"`
	Size int64     `json:"size"`
}

// publicAddress is where phones reach the server. The one in the environment wins.
func (a *admin) publicAddress(r *http.Request) (string, error) {
	if a.PublicURL != "" {
		return a.PublicURL, nil
	}
	return a.Store.PublicAddress(r.Context())
}

func (a *admin) settings(_ http.ResponseWriter, r *http.Request) (any, error) {
	address, err := a.publicAddress(r)
	if err != nil {
		return nil, err
	}
	all, err := a.Store.Backups()
	if err != nil {
		return nil, err
	}
	s := settings{Version: a.Version, Database: a.Store.Kind(), Address: address, Fixed: a.PublicURL != "", Backups: make([]backup, len(all))}
	for i, b := range all {
		s.Backups[i] = backup(b)
	}
	switch err := a.Store.BackupProblem(); {
	case errors.Is(err, store.ErrNoSpace):
		s.Problem = "no_space"
	case err != nil:
		s.Problem = "failed"
	}
	if _, domain, err := a.passkeysAt(r); err != nil {
		return nil, err
	} else if s.Passkeys, err = a.Store.PasskeyOwners(r.Context(), domain); err != nil {
		return nil, err
	}
	if s.SignIns, err = a.Store.SignIns(r.Context()); err != nil {
		return nil, err
	}
	s.Updates, err = a.updates(r, a.Updates.Found())
	return s, err
}

func (a *admin) changeAddress(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	if a.PublicURL != "" {
		return nil, &refusal{Status: http.StatusConflict, Code: "fixed", Message: "The address is set on the server itself, with PESACAST_PUBLIC_URL."}
	}
	var form struct {
		Address string
		proof
	}
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	address, err := config.PublicURL(form.Address)
	if err != nil || address == "" {
		return nil, invalid("address", "Enter an address that starts with https:// and has nothing after the name, like https://pay.example.co.ke.")
	}
	if _, err := a.confirm(r, p, form.proof); err != nil {
		return nil, err
	}
	if err := a.Store.SetPublicAddress(r.Context(), address); err != nil {
		return nil, err
	}
	a.Log.Info("the public address was changed", "person", p.ID)
	return nil, nil
}

func (a *admin) backUp(_ http.ResponseWriter, r *http.Request) (any, error) {
	b, err := a.Store.Backup(r.Context(), a.Now())
	switch {
	case errors.Is(err, store.ErrNoSpace):
		return nil, &refusal{Status: http.StatusServiceUnavailable, Code: "failed", Message: "The server does not have enough free space for a backup."}
	case err != nil:
		return nil, err
	}
	a.Log.Info("a backup was made", "bytes", b.Size)
	return backup(b), nil
}

func (a *admin) download(w http.ResponseWriter, r *http.Request, p store.Person) (any, error) {
	if !a.confirmed.has(token(r), a.Now()) && !a.withPasskey.has(token(r), a.Now()) {
		return nil, errConfirm
	}
	f, err := a.Store.OpenBackup(r.PathValue("backup"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := a.Store.Downloaded(r.Context(), r.PathValue("backup")); err != nil {
		return nil, err
	}
	a.Log.Info("a backup was downloaded", "person", p.ID)
	w.Header().Set("Content-Type", "application/vnd.sqlite3")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename=%q`, r.PathValue("backup"))) // a name we made
	http.ServeContent(w, r, "", time.Time{}, f)
	return written{}, nil
}
