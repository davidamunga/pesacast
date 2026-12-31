package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/davidamunga/pesacast/server/internal/auth"
)

// What someone signs in with besides a password: codes from an app, or a passkey (ADR-0042). The
// secret of the app and the recovery codes are sealed with the key file. Losing that file ends them.

// Second is what a person has.
type Second struct {
	App      bool // two-step sign-in is on
	Since    time.Time
	Codes    int  // recovery codes that are left
	Passkeys int  // those that work at the domain that was asked about
	Needed   bool // an owner decided that owners and managers must have one of the two
}

// Has says whether there is anything besides a password.
func (s Second) Has() bool { return s.App || s.Passkeys > 0 }

const secondNeeded = "second_step_needed"

func (s *Store) Second(ctx context.Context, personID, domain string) (v Second, err error) {
	var since sql.NullInt64
	err = s.queryRow(ctx, `SELECT (SELECT since FROM two_step WHERE person_id = ?), (SELECT count(*) FROM recovery_codes WHERE person_id = ?),
		(SELECT count(*) FROM passkeys WHERE person_id = ? AND domain = ?), (SELECT count(*) FROM settings WHERE name = ? AND value = 'on') > 0`,
		personID, personID, personID, domain, secondNeeded).Scan(&since, &v.Codes, &v.Passkeys, &v.Needed)
	if since.Valid {
		v.App, v.Since = true, time.UnixMilli(since.Int64).UTC()
	}
	return v, err
}

// Seconds is the same for everyone who has something, by the ID of the person. Of the recovery codes
// and of the time it says nothing.
func (s *Store) Seconds(ctx context.Context, domain string) (map[string]Second, error) {
	type has struct {
		person string
		Second
	}
	all, err := list(ctx, s, func(r scanner) (v has, err error) {
		return v, r.Scan(&v.person, &v.App, &v.Passkeys)
	}, `SELECT id, EXISTS (SELECT 1 FROM two_step t WHERE t.person_id = people.id),
		(SELECT count(*) FROM passkeys k WHERE k.person_id = people.id AND k.domain = ?) FROM people`, domain)
	out := map[string]Second{}
	for _, v := range all {
		out[v.person] = v.Second
	}
	return out, err
}

// SecondNeeded says whether owners and managers must have more than a password.
func (s *Store) SecondNeeded(ctx context.Context) (on bool, err error) {
	return on, s.queryRow(ctx, `SELECT count(*) > 0 FROM settings WHERE name = ? AND value = 'on'`, secondNeeded).Scan(&on)
}

// SetSecondNeeded also tells everyone's open pages, some of which may have to close.
func (s *Store) SetSecondNeeded(ctx context.Context, on bool) error {
	value, action := "off", didMakeSecondOptional
	if on {
		value, action = "on", didNeedSecond
	}
	err := s.write(ctx, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		if err := t.exec(`INSERT INTO settings (name, value) VALUES (?, ?)
			ON CONFLICT (name) DO UPDATE SET value = excluded.value`, secondNeeded, value); err != nil {
			return err
		}
		return t.noteServer(action, "")
	})
	if err != nil {
		return err
	}
	return s.tellEveryone(ctx)
}

func (s *Store) tellEveryone(ctx context.Context) error {
	people, err := list(ctx, s, func(r scanner) (id string, err error) { return id, r.Scan(&id) }, `SELECT id FROM people`)
	for _, id := range people {
		s.watching.tell(id)
	}
	return err
}

// SetTwoStep turns two-step sign-in on, or moves it to another app. The step is that of the code
// that proved the app has the secret. The recovery codes are new; earlier ones stop working.
func (s *Store) SetTwoStep(ctx context.Context, personID, session, secret string, step int64, now time.Time) (codes []string, err error) {
	codes = auth.NewRecoveryCodes()
	return codes, s.writeAbout(ctx, personID, func(t tx) error {
		action := didTurnTwoStepOn
		switch err := t.mustExist(`SELECT 1 FROM two_step WHERE person_id = ?`, personID); {
		case err == nil:
			action = didMoveTwoStep
		case !errors.Is(err, ErrNotFound):
			return err
		}
		if err := t.note(action, "", "people", personID, ""); err != nil {
			return err
		}
		if err := t.exec(`DELETE FROM two_step WHERE person_id = ?`, personID); err != nil {
			return err
		}
		if err := t.exec(`INSERT INTO two_step (person_id, secret, last_step, since) VALUES (?, ?, ?, ?)`,
			personID, s.key.Seal("two-step:"+personID, secret), step, now.UnixMilli()); err != nil {
			return err
		}
		return errors.Join(t.setCodes(personID, codes), t.endWeaker(personID, session))
	})
}

func (t tx) usedSecond(session string) error {
	return t.exec(`UPDATE sessions SET second = TRUE WHERE token_hash = ?`, hash(session))
}

// endWeaker is for when someone adds a second step: whoever else signed in with only their password
// may not be them.
func (t tx) endWeaker(personID, session string) error {
	return errors.Join(t.usedSecond(session), t.exec(`DELETE FROM sessions WHERE person_id = ? AND NOT second`, personID))
}

// UsedSecond says whether a sign-in used more than a password.
func (s *Store) UsedSecond(ctx context.Context, session string) (used bool, err error) {
	return used, notFound(s.queryRow(ctx, `SELECT second FROM sessions WHERE token_hash = ?`, hash(session)).Scan(&used))
}

// mustKeep is for someone who must have a second step, after one was taken away.
func (t tx) mustKeep(personID, domain string) error {
	err := t.mustExist(`SELECT 1 FROM two_step WHERE person_id = ? UNION ALL SELECT 1 FROM passkeys WHERE person_id = ? AND domain = ? LIMIT 1`, personID, personID, domain)
	if errors.Is(err, ErrNotFound) {
		return ErrStillNeeded
	}
	return err
}

// ErrStillNeeded is for taking away the last second step of someone who must have one.
var ErrStillNeeded = errors.New("a second step is still needed")

func (t tx) setCodes(personID string, codes []string) error {
	if err := t.exec(`DELETE FROM recovery_codes WHERE person_id = ?`, personID); err != nil {
		return err
	}
	for _, c := range codes {
		if err := t.exec(`INSERT INTO recovery_codes (person_id, code) VALUES (?, ?)`, personID, t.s.key.Seal("recovery:"+personID, c)); err != nil {
			return err
		}
	}
	return nil
}

// NewRecoveryCodes ends the earlier ones.
func (s *Store) NewRecoveryCodes(ctx context.Context, personID string) (codes []string, err error) {
	codes = auth.NewRecoveryCodes()
	return codes, s.write(ctx, func(t tx) error {
		if err := t.mustExist(`SELECT 1 FROM two_step WHERE person_id = ?`, personID); err != nil {
			return err
		}
		if err := t.note(didMakeCodes, "", "people", personID, ""); err != nil {
			return err
		}
		return t.setCodes(personID, codes)
	})
}

// TurnTwoStepOff also ends the recovery codes. Doing it twice is fine. Someone who must have a second
// step needs a passkey that works at the domain.
func (s *Store) TurnTwoStepOff(ctx context.Context, personID string, must bool, domain string) error {
	return s.writeAbout(ctx, personID, func(t tx) error {
		if err := t.mustExist(`SELECT 1 FROM two_step WHERE person_id = ?`, personID); err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil
			}
			return err
		}
		if err := t.note(didTurnTwoStepOff, "", "people", personID, ""); err != nil {
			return err
		}
		if err := t.removeTwoStep(personID); err != nil || !must {
			return err
		}
		return t.mustKeep(personID, domain)
	})
}

func (t tx) removeTwoStep(personID string) error {
	return errors.Join(t.exec(`DELETE FROM two_step WHERE person_id = ?`, personID), t.exec(`DELETE FROM recovery_codes WHERE person_id = ?`, personID))
}

func (t tx) removeSecond(personID string) error {
	return errors.Join(t.removeTwoStep(personID), t.exec(`DELETE FROM passkeys WHERE person_id = ?`, personID))
}

// UseCode says whether a code from the app or a recovery code works, and uses it up. Someone without
// two-step sign-in has no code that works.
func (s *Store) UseCode(ctx context.Context, p Person, typed string, now time.Time) (ok bool, err error) {
	typed, recovery := auth.CleanCode(typed)
	err = s.write(ctx, func(t tx) error {
		if recovery {
			ok, err = t.useRecoveryCode(p, typed)
			return err
		}
		var sealed string
		var last int64
		err := t.queryRow(`SELECT secret, last_step FROM two_step WHERE person_id = ?`, p.ID).Scan(&sealed, &last)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		secret, err := s.key.Open("two-step:"+p.ID, sealed)
		if err != nil {
			return err
		}
		step := auth.CodeStep(secret, typed, last, now)
		if ok = step > 0; !ok {
			return nil
		}
		return t.exec(`UPDATE two_step SET last_step = ? WHERE person_id = ?`, step, p.ID)
	})
	return ok && err == nil, err
}

func (t tx) useRecoveryCode(p Person, typed string) (bool, error) {
	all, err := texts(t.ctx, t.tx, t.s.bind(`SELECT code FROM recovery_codes WHERE person_id = ?`), p.ID)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(all, func(sealed string) bool {
		c, err := t.s.key.Open("recovery:"+p.ID, sealed)
		return err == nil && c == typed
	})
	if i < 0 {
		return false, nil
	}
	t.by = p // who may not be signed in yet
	if err := t.note(didUseCode, "", "people", p.ID, ""); err != nil {
		return false, err
	}
	return true, t.exec(`DELETE FROM recovery_codes WHERE person_id = ? AND code = ?`, p.ID, all[i])
}

// Passkey is one that a person added.
type Passkey struct {
	ID         string
	Person     string
	Name       string // the browser it was added in
	Domain     string
	Key        string // what the browser calls it
	Credential string // what is needed to check it
	Added      time.Time
	Used       time.Time // or zero
}

const passkeyColumns = `id, person_id, name, domain, credential_id, credential, created_at, used_at`

func scanPasskey(r scanner) (k Passkey, err error) {
	var added int64
	var used *int64
	err = r.Scan(&k.ID, &k.Person, &k.Name, &k.Domain, &k.Key, &k.Credential, &added, &used)
	k.Added, k.Used = time.UnixMilli(added).UTC(), instant(used)
	return k, err
}

// Passkeys lists those of a person, oldest first, whatever domain they work at.
func (s *Store) Passkeys(ctx context.Context, personID string) ([]Passkey, error) {
	return list(ctx, s, scanPasskey, `SELECT `+passkeyColumns+` FROM passkeys WHERE person_id = ? ORDER BY created_at, id`, personID)
}

// PasskeyOwners counts the people who have a passkey that works at a domain.
func (s *Store) PasskeyOwners(ctx context.Context, domain string) (n int, err error) {
	return n, s.queryRow(ctx, `SELECT count(DISTINCT person_id) FROM passkeys WHERE domain = ?`, domain).Scan(&n)
}

// PasskeyByKey finds the one that a browser used, and whose it is.
func (s *Store) PasskeyByKey(ctx context.Context, key, domain string) (k Passkey, p Person, err error) {
	if k, err = scanPasskey(s.queryRow(ctx, `SELECT `+passkeyColumns+` FROM passkeys WHERE credential_id = ? AND domain = ?`, clean(key), domain)); err != nil {
		return k, p, notFound(err)
	}
	err = s.queryRow(ctx, `SELECT id, name, email, role FROM people WHERE id = ?`, k.Person).Scan(&p.ID, &p.Name, &p.Email, &p.Role)
	return k, p, notFound(err)
}

// AddPasskey fills in the ID and the time.
func (s *Store) AddPasskey(ctx context.Context, k Passkey, session string, now time.Time) error {
	return s.writeAbout(ctx, k.Person, func(t tx) error {
		if err := t.note(didAddPasskey, "", "people", k.Person, k.Name); err != nil {
			return err
		}
		if err := t.exec(`INSERT INTO passkeys (`+passkeyColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, NULL)`,
			newID("pk"), k.Person, clean(k.Name), k.Domain, k.Key, k.Credential, now.UnixMilli()); err != nil {
			return err
		}
		return t.endWeaker(k.Person, session)
	})
}

// RemovePasskey keeps the last one of someone who must have a second step.
func (s *Store) RemovePasskey(ctx context.Context, personID, id string, must bool, domain string) error {
	return s.writeAbout(ctx, personID, func(t tx) error {
		var name string
		if err := t.queryRow(`DELETE FROM passkeys WHERE id = ? AND person_id = ? RETURNING name`, clean(id), personID).Scan(&name); err != nil {
			return notFound(err)
		}
		if must {
			if err := t.mustKeep(personID, domain); err != nil {
				return err
			}
		}
		return t.note(didRemovePasskey, "", "people", personID, name)
	})
}

// UsePasskey keeps what its last use changed, for someone who is signed in. It answers ErrNotFound if it was removed meanwhile.
func (s *Store) UsePasskey(ctx context.Context, k Passkey, session string, now time.Time) error {
	return s.write(ctx, func(t tx) error {
		if err := t.usePasskey(k, now); err != nil {
			return err
		}
		return t.usedSecond(session)
	})
}

func (t tx) usePasskey(k Passkey, now time.Time) error {
	var id string
	return notFound(t.queryRow(`UPDATE passkeys SET credential = ?, used_at = ? WHERE id = ? RETURNING id`, k.Credential, now.UnixMilli(), k.ID).Scan(&id))
}

// StartPasskeySession signs in the person whose passkey was checked.
func (s *Store) StartPasskeySession(ctx context.Context, k Passkey, device string, shared bool, now time.Time) (session string, err error) {
	err = s.write(ctx, func(t tx) error {
		if err := t.usePasskey(k, now); err != nil {
			return err
		}
		session, err = t.signIn(k.Person, device, shared, true, now)
		return err
	})
	if err != nil {
		return "", err
	}
	return session, nil
}

// ResetSecond is for someone who lost what they have. They are signed out everywhere, and then sign
// in with their password alone. Nobody can do it for themselves.
func (s *Store) ResetSecond(ctx context.Context, personID string) error {
	personID = clean(personID)
	return s.writeAbout(ctx, personID, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		if personID == t.by.ID {
			return ErrNotOwner
		}
		if err := t.note(didResetSecond, "", "people", personID, ""); err != nil {
			return err
		}
		return errors.Join(t.removeSecond(personID), t.exec(`DELETE FROM sessions WHERE person_id = ?`, personID))
	})
}

// WrongCode notes a code that did not work, like WrongPassword.
func (s *Store) WrongCode(ctx context.Context, p Person) error {
	return s.write(ctx, func(t tx) error { return t.failed(didFailCode, p, now()-time.Hour.Milliseconds()) })
}

// Ticket seals something for a browser to bring back. It cannot read or change it, and it works only
// for the same purpose and until the time.
func (s *Store) Ticket(purpose, text string, until time.Time) string {
	return s.key.Seal("ticket:"+purpose, strconv.FormatInt(until.UnixMilli(), 10)+" "+text)
}

func (s *Store) OpenTicket(purpose, ticket string, now time.Time) (text string, ok bool) {
	opened, err := s.key.Open("ticket:"+purpose, ticket)
	until, text, _ := strings.Cut(opened, " ")
	at, _ := strconv.ParseInt(until, 10, 64)
	return text, err == nil && now.UnixMilli() < at
}
