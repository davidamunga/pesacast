package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"github.com/davidamunga/pesacast/server/internal/payment"
)

// Who sends our email and SMS, and how many went out. See ADR-0048. This package keeps the settings
// without knowing what is in them: package message does.

// What a provider is for.
const (
	Email = "email"
	SMS   = "sms"
)

// ErrLimit says that as many messages went out today as the owner allows.
var ErrLimit = errors.New("the daily limit is reached")

type Provider struct {
	Kind     string // Email or SMS
	Adapter  string // which code of ours talks to it
	Settings []byte // JSON for the adapter, with its password or key
	Limit    int    // messages in a day, or 0
	// Paused is PausedRestored, or empty. A test that works ends it.
	Paused  string
	Tested  time.Time
	Problem string // of the last test, or empty
	Status  int
	Sent    int // today
}

func dayOf(at time.Time) string { return at.In(payment.Nairobi).Format(time.DateOnly) }

func sealedIn(kind string) string { return "provider " + kind }

// Provider gives ErrNotFound if there is none of this kind.
func (s *Store) Provider(ctx context.Context, kind string, now time.Time) (Provider, error) {
	p := Provider{Kind: kind}
	var sealed string
	var tested int64
	err := s.queryRow(ctx, `SELECT adapter, sealed_settings, daily_limit, paused, tested_at, problem, status,
			COALESCE((SELECT sent FROM messages_sent m WHERE m.kind = p.kind AND m.day = ?), 0)
		FROM providers p WHERE p.kind = ?`, dayOf(now), kind).
		Scan(&p.Adapter, &sealed, &p.Limit, &p.Paused, &tested, &p.Problem, &p.Status, &p.Sent)
	if err != nil {
		return p, notFound(err)
	}
	p.Tested = time.UnixMilli(tested)
	settings, err := s.key.Open(sealedIn(kind), sealed)
	p.Settings = []byte(settings)
	return p, err
}

// SetProvider keeps one that just passed a test, in place of the one before.
func (s *Store) SetProvider(ctx context.Context, p Provider, now time.Time) error {
	return s.write(ctx, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		action := map[string]string{Email: didSetUpEmail, SMS: didSetUpSMS}[p.Kind]
		switch err := t.mustExist(`SELECT 1 FROM providers WHERE kind = ?`, p.Kind); {
		case err == nil:
			action = map[string]string{Email: didChangeEmailSettings, SMS: didChangeSMS}[p.Kind]
		case !errors.Is(err, ErrNotFound):
			return err
		}
		if err := t.exec(`INSERT INTO providers (kind, adapter, sealed_settings, daily_limit, tested_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (kind) DO UPDATE SET adapter = excluded.adapter, sealed_settings = excluded.sealed_settings, daily_limit = excluded.daily_limit,
				tested_at = excluded.tested_at, paused = '', problem = '', status = 0`,
			p.Kind, p.Adapter, s.key.Seal(sealedIn(p.Kind), string(p.Settings)), p.Limit, now.UnixMilli()); err != nil {
			return err
		}
		return t.noteServer(action, "")
	})
}

// SetSMSLimit changes only how many may go out in a day, which needs no test.
func (s *Store) SetSMSLimit(ctx context.Context, limit int) error {
	return s.write(ctx, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		if err := t.mustExist(`SELECT 1 FROM providers WHERE kind = ?`, SMS); err != nil {
			return err
		}
		if err := t.exec(`UPDATE providers SET daily_limit = ? WHERE kind = ?`, limit, SMS); err != nil {
			return err
		}
		return t.noteServer(didChangeSMSLimit, strconv.Itoa(limit))
	})
}

// TestedProvider keeps how a later test went.
func (s *Store) TestedProvider(ctx context.Context, kind, problem string, status int, now time.Time) error {
	return s.write(ctx, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		if err := t.mustExist(`SELECT 1 FROM providers WHERE kind = ?`, kind); err != nil {
			return err
		}
		if err := t.exec(`UPDATE providers SET tested_at = ?, problem = ?, status = ?, paused = CASE WHEN ? = '' THEN '' ELSE paused END WHERE kind = ?`,
			now.UnixMilli(), problem, status, problem, kind); err != nil {
			return err
		}
		return t.noteServer(map[string]string{Email: didTestEmail, SMS: didTestSMS}[kind], "")
	})
}

// RemoveProvider forgets its settings. How many went out today stays, so that setting it up again is
// no way around the limit.
func (s *Store) RemoveProvider(ctx context.Context, kind string) error {
	return s.write(ctx, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		if err := t.mustExist(`SELECT 1 FROM providers WHERE kind = ?`, kind); err != nil {
			return err
		}
		if err := t.noteServer(map[string]string{Email: didTurnEmailOff, SMS: didTurnSMSOff}[kind], ""); err != nil {
			return err
		}
		return t.exec(`DELETE FROM providers WHERE kind = ?`, kind)
	})
}

// CountMessage counts one before it goes out, so that many at once cannot pass the limit. An SMS counts
// as the parts that it is charged as. It gives ErrLimit if it may not go out today. A limit of 0 is none.
func (s *Store) CountMessage(ctx context.Context, kind string, parts, limit int, now time.Time) error {
	return s.write(ctx, func(t tx) error {
		day := dayOf(now)
		var sent int
		err := t.queryRow(`SELECT sent FROM messages_sent WHERE kind = ? AND day = ?`, kind, day).Scan(&sent)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if limit > 0 && sent+parts > limit {
			return ErrLimit
		}
		if err := t.exec(`DELETE FROM messages_sent WHERE kind = ? AND day < ?`, kind, day); err != nil {
			return err
		}
		return t.exec(`INSERT INTO messages_sent (kind, day, sent) VALUES (?, ?, ?)
			ON CONFLICT (kind, day) DO UPDATE SET sent = messages_sent.sent + excluded.sent`, kind, day, parts)
	})
}

// UncountMessage is for one that surely did not go out. at is when it was counted.
func (s *Store) UncountMessage(ctx context.Context, kind string, parts int, at time.Time) error {
	return s.write(ctx, func(t tx) error {
		return t.exec(`UPDATE messages_sent SET sent = sent - ? WHERE kind = ? AND day = ? AND sent >= ?`, parts, kind, dayOf(at), parts)
	})
}

// SMSSender is the name that SMS of a business come from.
type SMSSender struct {
	Business Business
	Name     string // empty for the one in the settings
}

func (s *Store) SMSSenders(ctx context.Context) ([]SMSSender, error) {
	return list(ctx, s, func(r scanner) (v SMSSender, err error) {
		return v, r.Scan(&v.Business.ID, &v.Business.Name, &v.Name)
	}, `SELECT id, name, sms_sender FROM businesses ORDER BY created_at, id`)
}

func (s *Store) SetSMSSender(ctx context.Context, business BusinessID, name string) error {
	return s.write(ctx, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		if err := t.note(didChangeSMSSender, business, "businesses", string(business), name); err != nil {
			return err
		}
		return t.exec(`UPDATE businesses SET sms_sender = ? WHERE id = ?`, clean(name), business)
	})
}
