package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Owner is the role that runs the whole server. Everyone else sees only the businesses they were
// given. What each role may do there is decided in package api.
const (
	Owner   = "owner"
	Manager = "manager"
	Finance = "finance"
	Viewer  = "viewer"
)

// Person is someone who signs in to the admin.
type Person struct {
	ID    string
	Name  string
	Email string // lower-cased by the caller
	Role  string
}

const (
	setupLink = "setup"
	resetLink = "reset"
	LinkLasts = 24 * time.Hour

	// A session ends after this long unused, and in any case when an owner decided (SignIns). These
	// are the longest that they can choose.
	sessionUnused = 30 * 24 * time.Hour
	SessionLasts  = 90 * 24 * time.Hour
	SharedLasts   = 24 * time.Hour // on a shared device
)

var (
	// ErrLinkEnded covers a link that was used, ran out, was replaced or never existed.
	ErrLinkEnded    = errors.New("the link has ended")
	ErrAlreadySetUp = errors.New("PesaCast is already set up")
)

const ownerExists = `SELECT 1 FROM people WHERE role = '` + Owner + `' LIMIT 1`

// IsSetUp says whether the server has an owner.
func (s *Store) IsSetUp(ctx context.Context) (bool, error) {
	var one int
	err := s.queryRow(ctx, ownerExists).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// NewSetupLink returns the code that lets its holder become the first owner. Earlier ones stop working.
func (s *Store) NewSetupLink(ctx context.Context, now time.Time) (code string, err error) {
	code = newID("setup")
	return code, s.write(ctx, func(t tx) error {
		if err := t.mustNotBeSetUp(); err != nil {
			return err
		}
		return t.addLink(setupLink, nil, code, now)
	})
}

// NewResetLink returns the code that sets a new password for one person. Earlier ones stop working.
func (s *Store) NewResetLink(ctx context.Context, personID string, now time.Time) (code string, err error) {
	code = newID("reset")
	return code, s.write(ctx, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		if err := t.note(didMakeResetLink, "", "people", personID, ""); err != nil {
			return err
		}
		return t.addLink(resetLink, &personID, code, now)
	})
}

func (t tx) mustNotBeSetUp() error {
	switch err := t.mustExist(ownerExists); {
	case err == nil:
		return ErrAlreadySetUp
	case !errors.Is(err, ErrNotFound):
		return err
	}
	return nil
}

func (t tx) addLink(kind string, personID *string, code string, now time.Time) error {
	var err error
	if personID == nil {
		err = t.exec(`DELETE FROM links WHERE kind = ?`, kind)
	} else {
		err = t.exec(`DELETE FROM links WHERE kind = ? AND person_id = ?`, kind, *personID)
	}
	if err != nil {
		return err
	}
	return t.exec(`INSERT INTO links (code_hash, kind, person_id, ends_at, made_by) VALUES (?, ?, ?, ?, ?)`,
		hash(code), kind, personID, now.Add(LinkLasts).UnixMilli(), t.by.ID)
}

// useLink removes a link while reading it, so it cannot work twice.
func (t tx) useLink(kind, code string, now time.Time) (personID, madeBy string, err error) {
	var id sql.NullString
	err = t.queryRow(`DELETE FROM links WHERE code_hash = ? AND kind = ? AND ends_at > ? RETURNING person_id, made_by`,
		hash(code), kind, now.UnixMilli()).Scan(&id, &madeBy)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrLinkEnded
	}
	return id.String, madeBy, err
}

// CheckSetupLink returns nil if the code would work now. It does not use it up.
func (s *Store) CheckSetupLink(ctx context.Context, code string, now time.Time) error {
	var one int
	err := s.queryRow(ctx, `SELECT 1 FROM links WHERE code_hash = ? AND kind = ? AND ends_at > ?`,
		hash(code), setupLink, now.UnixMilli()).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrLinkEnded
	}
	return err
}

// CheckResetLink says whose password the code would change. It does not use it up. One that was made on
// the server itself is for an owner whom nobody else can help: it also takes away what they have
// besides the password.
func (s *Store) CheckResetLink(ctx context.Context, code string, now time.Time) (p Person, onServer bool, err error) {
	err = s.queryRow(ctx, `SELECT p.id, p.name, p.email, p.role, l.made_by = '' FROM links l JOIN people p ON p.id = l.person_id
		WHERE l.code_hash = ? AND l.kind = ? AND l.ends_at > ?`, hash(code), resetLink, now.UnixMilli()).Scan(&p.ID, &p.Name, &p.Email, &p.Role, &onServer)
	if errors.Is(err, sql.ErrNoRows) {
		return p, false, ErrLinkEnded
	}
	return p, onServer, err
}

// SetUp makes the first owner and signs them in. The ID and role of p are filled in here.
func (s *Store) SetUp(ctx context.Context, code string, p Person, passwordHash, device string, now time.Time) (_ Person, session string, err error) {
	p = Person{newID("per"), clean(p.Name), clean(p.Email), Owner}
	err = s.write(ctx, func(t tx) error {
		if err := t.mustNotBeSetUp(); err != nil {
			return err
		}
		if _, _, err := t.useLink(setupLink, code, now); err != nil {
			return err
		}
		if err := t.exec(`INSERT INTO people (id, name, email, password_hash, role, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			p.ID, p.Name, p.Email, passwordHash, p.Role, now.UnixMilli()); err != nil {
			return err
		}
		t.by = p
		if err := t.noteServer(didSetUp, device); err != nil {
			return err
		}
		session, err = t.addSession(p.ID, device, now)
		return err
	})
	if err != nil {
		return Person{}, "", err
	}
	return p, session, nil
}

// ResetPassword sets a new password, and ends every session the person had. With signIn it also starts
// one.
func (s *Store) ResetPassword(ctx context.Context, code, passwordHash, device string, signIn, second bool, now time.Time) (p Person, session string, err error) {
	err = s.write(ctx, func(t tx) error {
		id, madeBy, err := t.useLink(resetLink, code, now)
		if err != nil {
			return err
		}
		if err := t.queryRow(`UPDATE people SET password_hash = ? WHERE id = ? RETURNING id, name, email, role`,
			passwordHash, id).Scan(&p.ID, &p.Name, &p.Email, &p.Role); err != nil {
			return notFound(err)
		}
		if err := t.exec(`DELETE FROM sessions WHERE person_id = ?`, id); err != nil {
			return err
		}
		t.by = p
		if err := t.note(didResetPassword, "", "people", id, device); err != nil {
			return err
		}
		if madeBy == "" {
			if err := t.removeSecond(id); err != nil {
				return err
			}
		}
		if !signIn {
			return nil
		}
		if session, err = t.addSession(id, device, now); err != nil || !second {
			return err
		}
		return t.usedSecond(session)
	})
	if err != nil {
		return Person{}, "", err
	}
	s.watching.tell(p.ID)
	return p, session, nil
}

// PersonByEmail also returns the hash to check their password against.
func (s *Store) PersonByEmail(ctx context.Context, email string) (p Person, passwordHash string, err error) {
	err = s.queryRow(ctx, `SELECT id, name, email, role, password_hash FROM people WHERE email = ?`, clean(email)).
		Scan(&p.ID, &p.Name, &p.Email, &p.Role, &passwordHash)
	return p, passwordHash, notFound(err)
}

func (s *Store) Owners(ctx context.Context) ([]Person, error) {
	return list(ctx, s, func(r scanner) (p Person, err error) {
		return p, r.Scan(&p.ID, &p.Name, &p.Email, &p.Role)
	}, `SELECT id, name, email, role FROM people WHERE role = ? ORDER BY created_at, id`, Owner)
}

// StartSession signs a person in. passwordHash is the one their password was checked against: if it
// was changed in the meantime, the answer is ErrNotFound.
func (s *Store) StartSession(ctx context.Context, personID, passwordHash, device string, shared, second bool, now time.Time) (session string, err error) {
	err = s.write(ctx, func(t tx) error {
		if err := t.mustExist(`SELECT 1 FROM people WHERE id = ? AND password_hash = ?`, personID, passwordHash); err != nil {
			return err
		}
		session, err = t.signIn(personID, device, shared, second, now)
		return err
	})
	if err != nil {
		return "", err
	}
	return session, nil
}

func (t tx) signIn(personID, device string, shared, second bool, now time.Time) (session string, err error) {
	p := Person{ID: personID}
	if err := t.queryRow(`SELECT name FROM people WHERE id = ?`, personID).Scan(&p.Name); err != nil {
		return "", notFound(err)
	}
	t.by = p
	if err := t.noteNamed(didSignIn, "", p.ID, p.Name, device); err != nil {
		return "", err
	}
	if session, err = t.addSession(personID, device, now); err != nil {
		return "", err
	}
	if second {
		if err := t.usedSecond(session); err != nil {
			return "", err
		}
	}
	if !shared {
		return session, nil
	}
	lasts, err := t.s.SignIns(t.ctx)
	if err != nil {
		return "", err
	}
	return session, t.exec(`UPDATE sessions SET ends_at = ? WHERE token_hash = ?`, now.Add(lasts.shared()).UnixMilli(), hash(session))
}

// writeAbout also tells the person's open pages, some of which may have to close.
func (s *Store) writeAbout(ctx context.Context, personID string, do func(tx) error) error {
	err := s.write(ctx, do)
	if err == nil {
		s.watching.tell(personID)
	}
	return err
}

func (t tx) addSession(personID, device string, now time.Time) (string, error) {
	token, at := newID("ses"), now.UnixMilli()
	return token, t.exec(`INSERT INTO sessions (token_hash, id, device, person_id, created_at, last_used_at) VALUES (?, ?, ?, ?, ?, ?)`,
		hash(token), newID("dev"), clean(device), personID, at, at)
}

// PersonBySession says who is signed in, and keeps the session going. Where someone has two-step
// sign-in, one that began with the password alone does not count.
func (s *Store) PersonBySession(ctx context.Context, session string, now time.Time) (p Person, err error) {
	live, err := s.liveAt(ctx, now)
	if err != nil {
		return p, err
	}
	var used int64
	err = s.queryRow(ctx, `SELECT p.id, p.name, p.email, p.role, s.last_used_at FROM sessions s JOIN people p ON p.id = s.person_id
		WHERE s.token_hash = ? AND (s.second OR NOT EXISTS (SELECT 1 FROM two_step w WHERE w.person_id = p.id)) AND `+liveSession,
		append([]any{hash(session)}, live...)...).
		Scan(&p.ID, &p.Name, &p.Email, &p.Role, &used)
	if err != nil {
		return Person{}, notFound(err)
	}
	if now.Sub(time.UnixMilli(used)) >= time.Hour {
		// Not worth failing for: with a full disk, the admin is where the owner looks.
		_ = s.write(ctx, func(t tx) error {
			return t.exec(`UPDATE sessions SET last_used_at = ? WHERE token_hash = ?`, now.UnixMilli(), hash(session))
		})
	}
	return p, nil
}

// EndSession signs out. Doing it twice is fine.
func (s *Store) EndSession(ctx context.Context, session string) error {
	var personID string
	err := s.write(ctx, func(t tx) error {
		err := t.queryRow(`DELETE FROM sessions WHERE token_hash = ? RETURNING person_id`, hash(session)).Scan(&personID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	})
	if err == nil && personID != "" {
		s.watching.tell(personID)
	}
	return err
}

// Session is one browser that a person is signed in with.
type Session struct {
	ID     string
	Device string
	Used   time.Time // to the hour
	This   bool      // the one that asks
}

// liveSession is about a session s that still works. liveAt gives its values.
const liveSession = `s.created_at > ? AND s.last_used_at > ? AND (s.ends_at IS NULL OR s.ends_at > ?)`

func (s *Store) liveAt(ctx context.Context, now time.Time) ([]any, error) {
	lasts, err := s.SignIns(ctx)
	return []any{now.Add(-lasts.usual()).UnixMilli(), now.Add(-sessionUnused).UnixMilli(), now.UnixMilli()}, err
}

func (t tx) endOld(now time.Time) error {
	live, err := t.s.liveAt(t.ctx, now)
	if err != nil {
		return err
	}
	return t.exec(`DELETE FROM sessions WHERE created_at <= ? OR last_used_at <= ? OR ends_at <= ?`, live...)
}

// SignIns is how long a sign-in lasts, which an owner decides.
type SignIns struct {
	Days        int `json:"days"`
	SharedHours int `json:"shared_hours"` // on a shared device
}

func (l SignIns) usual() time.Duration  { return time.Duration(l.Days) * 24 * time.Hour }
func (l SignIns) shared() time.Duration { return time.Duration(l.SharedHours) * time.Hour }

func (l SignIns) Valid() bool {
	return l.Days >= 1 && l.usual() <= SessionLasts && l.SharedHours >= 1 && l.shared() <= SharedLasts
}

const signInsLast = "sign_ins_last"

func (s *Store) SignIns(ctx context.Context) (l SignIns, err error) {
	var value string
	err = s.queryRow(ctx, `SELECT value FROM settings WHERE name = ?`, signInsLast).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return SignIns{Days: 90, SharedHours: 12}, nil
	}
	if err != nil {
		return l, err
	}
	return l, json.Unmarshal([]byte(value), &l)
}

// SetSignIns counts for everyone who is signed in too. A longer time does not bring back a sign-in
// that had ended.
func (s *Store) SetSignIns(ctx context.Context, l SignIns, now time.Time) error {
	value, err := json.Marshal(l)
	if err != nil {
		return err
	}
	err = s.write(ctx, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		if err := t.endOld(now); err != nil {
			return err
		}
		if err := t.exec(`INSERT INTO settings (name, value) VALUES (?, ?)
			ON CONFLICT (name) DO UPDATE SET value = excluded.value`, signInsLast, string(value)); err != nil {
			return err
		}
		if err := t.exec(`UPDATE sessions SET ends_at = created_at + ? WHERE ends_at IS NOT NULL`, l.shared().Milliseconds()); err != nil {
			return err
		}
		return t.noteServer(didChangeSignIns, fmt.Sprintf("%d d, %d h", l.Days, l.SharedHours))
	})
	if err != nil {
		return err
	}
	return s.tellEveryone(ctx)
}

// Sessions lists where a person is signed in: this browser, then the last used first.
func (s *Store) Sessions(ctx context.Context, personID, session string, now time.Time) ([]Session, error) {
	live, err := s.liveAt(ctx, now)
	if err != nil {
		return nil, err
	}
	return list(ctx, s, func(r scanner) (v Session, err error) {
		var used int64
		err = r.Scan(&v.ID, &v.Device, &used, &v.This)
		v.Used = time.UnixMilli(used).UTC()
		return v, err
	}, `SELECT id, device, last_used_at, token_hash = ? AS this FROM sessions s WHERE person_id = ? AND `+liveSession+` ORDER BY this DESC, last_used_at DESC, id`,
		append([]any{hash(session), personID}, live...)...)
}

// EndSessionByID signs a person out of one browser. Doing it twice is fine.
func (s *Store) EndSessionByID(ctx context.Context, personID, id string) error {
	return s.writeAbout(ctx, personID, func(t tx) error {
		var device string
		err := t.queryRow(`DELETE FROM sessions WHERE person_id = ? AND id = ? RETURNING device`, personID, clean(id)).Scan(&device)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return t.note(didEndSession, "", "people", personID, device)
	})
}

// EndOtherSessions signs a person out everywhere but here.
func (s *Store) EndOtherSessions(ctx context.Context, personID, session string) error {
	return s.writeAbout(ctx, personID, func(t tx) error {
		if err := t.mustExist(`SELECT 1 FROM sessions WHERE person_id = ? AND token_hash <> ? LIMIT 1`, personID, hash(session)); err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil // there are none
			}
			return err
		}
		if err := t.note(didEndSession, "", "people", personID, ""); err != nil {
			return err
		}
		return t.endOthers(personID, session)
	})
}

func (t tx) endOthers(personID, session string) error {
	return t.exec(`DELETE FROM sessions WHERE person_id = ? AND token_hash <> ?`, personID, hash(session))
}

func (s *Store) RenamePerson(ctx context.Context, personID, name string) error {
	return s.write(ctx, func(t tx) error {
		var old string
		if err := t.queryRow(`SELECT name FROM people WHERE id = ?`, personID).Scan(&old); err != nil {
			return notFound(err)
		}
		if old == clean(name) {
			return nil
		}
		if err := t.noteNamed(didRenamePerson, "", personID, old, name); err != nil {
			return err
		}
		return t.exec(`UPDATE people SET name = ? WHERE id = ?`, clean(name), personID)
	})
}

// ErrTaken means someone else has this email.
var ErrTaken = errors.New("the email is taken")

// ChangeEmail and ChangePassword take the hash that the current password was checked against. If it
// was changed in the meantime, the answer is ErrNotFound.
func (s *Store) ChangeEmail(ctx context.Context, personID, passwordHash, email string) error {
	return s.write(ctx, func(t tx) error {
		if err := t.mustExist(`SELECT 1 FROM people WHERE id = ? AND password_hash = ?`, personID, passwordHash); err != nil {
			return err
		}
		switch err := t.mustExist(`SELECT 1 FROM people WHERE email = ? AND id <> ?`, clean(email), personID); {
		case err == nil:
			return ErrTaken
		case !errors.Is(err, ErrNotFound):
			return err
		}
		if err := t.note(didChangeEmail, "", "people", personID, ""); err != nil {
			return err
		}
		return t.exec(`UPDATE people SET email = ? WHERE id = ?`, clean(email), personID)
	})
}

// ChangePassword also signs the person out everywhere but here, and ends their reset links.
func (s *Store) ChangePassword(ctx context.Context, personID, passwordHash, newHash, session string) error {
	return s.writeAbout(ctx, personID, func(t tx) error {
		if err := t.mustExist(`SELECT 1 FROM people WHERE id = ? AND password_hash = ?`, personID, passwordHash); err != nil {
			return err
		}
		if err := t.note(didChangePassword, "", "people", personID, ""); err != nil {
			return err
		}
		if err := t.exec(`UPDATE people SET password_hash = ? WHERE id = ?`, newHash, personID); err != nil {
			return err
		}
		if err := t.exec(`DELETE FROM links WHERE person_id = ?`, personID); err != nil {
			return err
		}
		return t.endOthers(personID, session)
	})
}

// DeleteEnded removes sessions, links and codes that no longer work.
func (s *Store) DeleteEnded(ctx context.Context, now time.Time) error {
	return s.write(ctx, func(t tx) error {
		if err := t.exec(`DELETE FROM links WHERE ends_at <= ?`, now.UnixMilli()); err != nil {
			return err
		}
		if err := t.exec(`DELETE FROM invites WHERE ends_at <= ?`, now.UnixMilli()); err != nil {
			return err
		}
		if err := t.exec(`DELETE FROM connect_codes WHERE ends_at <= ?`, now.UnixMilli()); err != nil {
			return err
		}
		return t.endOld(now)
	})
}

// BrowserMark is kept by a browser that a person signed in with. It proves only that: strangers who
// guess at the account then cannot slow this browser down.
func (s *Store) BrowserMark(personID string) string { return s.key.Seal("browser:"+personID, "ok") }

func (s *Store) IsBrowserMark(personID, mark string) bool {
	_, err := s.key.Open("browser:"+personID, mark)
	return err == nil
}
