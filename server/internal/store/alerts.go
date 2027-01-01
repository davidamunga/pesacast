package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/davidamunga/pesacast/server/internal/payment"
)

// Alerts send an email or SMS about some payments. See ADR-0050. A new payment leaves a note, which
// package alerts reads to make the messages, and then sends them.

const (
	maxAlerts     = 50 // in a business
	maxRecipients = 50

	// TooLate is how long after a payment nothing is sent about it any more.
	TooLate = time.Hour
)

// PausedNobody is for an alert whose last recipient was removed. The other reasons are PausedPerson and
// PausedRestored.
const PausedNobody = "nobody"

// What became of a message. Waiting and Failed are as for deliveries.
const (
	Sending = "sending"
	Sent    = "sent"   // the provider took it
	Unsure  = "unsure" // it may have been sent
)

// Why a message was not sent, next to the reasons of package message.
const (
	ProblemLate       = "late"        // the payment arrived too late
	ProblemAlertLimit = "alert_limit" // for SMS of this alert today
	ProblemLimit      = "limit"       // for the whole server today
	ProblemNotSetUp   = "not_set_up"  // there is no provider
	ProblemPaused     = "paused"      // the provider waits for a test, after a restore
	ProblemChanged    = "changed"     // the alert was changed or turned off meanwhile
)

var (
	ErrTooMany = errors.New("there are as many as there can be")
	ErrExists  = errors.New("it is there already")
)

// Recipient is someone an alert can send to.
type Recipient struct {
	ID      string
	Kind    string // Email or SMS
	Name    string
	Address string    // or a phone number, like +254712345678
	Tested  time.Time // when a provider last took a message for them, or zero
}

// Action is one recipient of an alert, and what they get.
type Action struct {
	Recipient string // an id
	Text      string
}

type Alert struct {
	ID       string
	Name     string
	Out      bool // money that goes out, or else money that comes in
	Account  string
	NumberID string
	Lowest   *int64 // in cents
	Highest  *int64
	Word     string // in the other person's name
	From, To int    // hours in Kenya. The same for the whole day
	SMSLimit int    // in a day
	Actions  []Action

	Paused  string // why it is off, or empty
	OnSince time.Time
	Last    LastMessage
}

// LastMessage is how the newest payment of an alert went. If it had several messages, it is the one that
// went worst.
type LastMessage struct {
	Kind, State, Problem string // empty if there was none yet
	At                   time.Time
}

// Fits says whether a payment is one that the alert is about.
func (r Alert) Fits(p StoredPayment) bool {
	if payment.Moved(p.Direction) || (p.Direction != received) != r.Out {
		return false
	}
	hour := p.Time.In(payment.Nairobi).Hour()
	switch {
	case r.Account != "" && p.Account != r.Account,
		r.NumberID != "" && p.NumberID != r.NumberID,
		r.Lowest != nil && p.Amount < *r.Lowest,
		r.Highest != nil && p.Amount > *r.Highest,
		!strings.Contains(strings.ToLower(p.Party), strings.ToLower(r.Word)),
		r.From < r.To && (hour < r.From || hour >= r.To),
		r.From > r.To && hour < r.From && hour >= r.To: // past midnight
		return false
	}
	return true
}

func (s *Store) Recipients(ctx context.Context, business BusinessID) ([]Recipient, error) {
	return list(ctx, s, scanRecipient, selectRecipients+`ORDER BY created_at, id`, business)
}

func (s *Store) Recipient(ctx context.Context, business BusinessID, id string) (Recipient, error) {
	v, err := scanRecipient(s.queryRow(ctx, selectRecipients+`AND id = ?`, business, clean(id)))
	return v, notFound(err)
}

const selectRecipients = `SELECT id, kind, name, address, tested_at FROM recipients WHERE business_id = ? `

func scanRecipient(r scanner) (v Recipient, err error) {
	var tested *int64
	err = r.Scan(&v.ID, &v.Kind, &v.Name, &v.Address, &tested)
	v.Tested = instant(tested)
	return v, err
}

// AddRecipients adds all of them or none. It gives ErrExists if an address is there already, and then
// one id for each that was not.
func (s *Store) AddRecipients(ctx context.Context, business BusinessID, all ...Recipient) (ids []string, err error) {
	err = s.write(ctx, func(t tx) error {
		ids = nil
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		if err := t.mustExist(`SELECT 1 FROM businesses WHERE id = ?`, business); err != nil {
			return err
		}
		for _, v := range all {
			switch err := t.mustExist(`SELECT 1 FROM recipients WHERE business_id = ? AND kind = ? AND address = ?`, business, v.Kind, clean(v.Address)); {
			case err == nil:
				return ErrExists
			case !errors.Is(err, ErrNotFound):
				return err
			}
			if err := t.room("recipients", business, maxRecipients); err != nil {
				return err
			}
			id := newID("rcp")
			if err := t.exec(`INSERT INTO recipients (id, business_id, kind, name, address, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
				id, business, v.Kind, clean(v.Name), clean(v.Address), now()); err != nil {
				return err
			}
			if err := t.noteNamed(didAddRecipient, business, id, "", "", "by_"+v.Kind); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return nil
	})
	return ids, err
}

func (t tx) room(table string, business BusinessID, most int) error {
	var n int
	if err := t.queryRow(`SELECT COUNT(*) FROM `+table+` WHERE business_id = ?`, business).Scan(&n); err != nil {
		return err
	}
	if n >= most {
		return ErrTooMany
	}
	return nil
}

// RemoveRecipient takes them out of every alert. An alert without any is turned off.
func (s *Store) RemoveRecipient(ctx context.Context, business BusinessID, id string) error {
	id = clean(id)
	return s.write(ctx, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		var kind string
		if err := t.queryRow(`SELECT kind FROM recipients WHERE id = ? AND business_id = ?`, id, business).Scan(&kind); err != nil {
			return notFound(err)
		}
		return errors.Join(
			t.noteNamed(didRemoveRecipient, business, id, "", "", "by_"+kind),
			t.drop(business, `recipient_id = ?`, id),
			t.exec(`DELETE FROM alert_actions WHERE recipient_id = ? AND business_id = ?`, id, business),
			t.exec(`UPDATE alerts SET paused = ? WHERE business_id = ? AND paused = '' AND NOT EXISTS (SELECT 1 FROM alert_actions a WHERE a.alert_id = alerts.id)`,
				PausedNobody, business),
			t.exec(`DELETE FROM recipients WHERE id = ? AND business_id = ?`, id, business))
	})
}

// drop gives up on messages that wait.
func (t tx) drop(business BusinessID, which string, id string) error {
	return t.exec(`UPDATE alert_messages SET state = ?, problem = ?, address = '', text = '' WHERE business_id = ? AND state = ? AND `+which,
		Failed, ProblemChanged, business, Waiting, id)
}

// TestedRecipient notes that a provider took a test for them.
func (s *Store) TestedRecipient(ctx context.Context, business BusinessID, id string, at time.Time) error {
	return s.write(ctx, func(t tx) error {
		var kind string
		if err := t.queryRow(`UPDATE recipients SET tested_at = ? WHERE id = ? AND business_id = ? RETURNING kind`, at.UnixMilli(), clean(id), business).Scan(&kind); err != nil {
			return notFound(err)
		}
		return t.noteNamed(didTestRecipient, business, clean(id), "", "", "by_"+kind)
	})
}

const selectAlerts = `SELECT r.id, r.name, r.way, r.account, COALESCE(r.number_id, ''), r.lowest, r.highest, r.word, r.from_hour, r.to_hour, r.sms_limit, r.paused, r.on_since,
	COALESCE(m.kind, ''), COALESCE(m.state, ''), COALESCE(m.problem, ''), m.made_at
	FROM alerts r LEFT JOIN alert_messages m ON m.id = (SELECT id FROM alert_messages WHERE alert_id = r.id AND state NOT IN ('waiting', 'sending')
		ORDER BY made_at DESC, CASE state WHEN 'failed' THEN 0 WHEN 'unsure' THEN 1 ELSE 2 END, id LIMIT 1)
	WHERE r.business_id = ? `

const (
	moneyIn  = "in"
	moneyOut = "out"
)

func (r Alert) way() string {
	if r.Out {
		return moneyOut
	}
	return moneyIn
}

func scanAlert(s scanner) (r Alert, err error) {
	var way string
	var since int64
	var last *int64
	err = s.Scan(&r.ID, &r.Name, &way, &r.Account, &r.NumberID, &r.Lowest, &r.Highest, &r.Word, &r.From, &r.To, &r.SMSLimit, &r.Paused, &since,
		&r.Last.Kind, &r.Last.State, &r.Last.Problem, &last)
	r.Out, r.OnSince, r.Last.At = way == moneyOut, time.UnixMilli(since).UTC(), instant(last)
	return r, err
}

func (s *Store) Alerts(ctx context.Context, business BusinessID) ([]Alert, error) {
	return s.alerts(ctx, business, ``)
}

func (s *Store) Alert(ctx context.Context, business BusinessID, id string) (Alert, error) {
	all, err := s.alerts(ctx, business, `AND r.id = ? `, clean(id))
	if err != nil || len(all) == 0 {
		return Alert{}, errors.Join(err, notFoundIf(err == nil))
	}
	return all[0], nil
}

func notFoundIf(missing bool) error {
	if missing {
		return ErrNotFound
	}
	return nil
}

func (s *Store) alerts(ctx context.Context, business BusinessID, which string, args ...any) ([]Alert, error) {
	all, err := list(ctx, s, scanAlert, selectAlerts+which+`ORDER BY r.created_at, r.id`, append([]any{business}, args...)...)
	if err != nil || len(all) == 0 {
		return nil, err
	}
	type of struct {
		alert string
		Action
	}
	actions, err := list(ctx, s, func(r scanner) (a of, err error) {
		return a, r.Scan(&a.alert, &a.Recipient, &a.Text)
	}, `SELECT alert_id, recipient_id, text FROM alert_actions WHERE business_id = ? ORDER BY alert_id, position`, business)
	for _, a := range actions {
		if i := slices.IndexFunc(all, func(r Alert) bool { return r.ID == a.alert }); i >= 0 {
			all[i].Actions = append(all[i].Actions, a.Action)
		}
	}
	return all, err
}

// AddAlert makes one that is on. ErrNotFound is for a number or recipient that is not there.
func (s *Store) AddAlert(ctx context.Context, business BusinessID, r Alert, at time.Time) (id string, err error) {
	id = newID("alr")
	return id, s.write(ctx, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		if err := t.mustExist(`SELECT 1 FROM businesses WHERE id = ?`, business); err != nil {
			return err
		}
		if err := t.room("alerts", business, maxAlerts); err != nil {
			return err
		}
		number, err := t.numberOf(business, r)
		if err != nil {
			return err
		}
		if err := t.exec(`INSERT INTO alerts (id, business_id, name, way, account, number_id, lowest, highest, word, from_hour, to_hour, sms_limit, paused, on_since, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?)`, id, business, clean(r.Name), r.way(), clean(r.Account), number, r.Lowest, r.Highest, clean(r.Word),
			r.From, r.To, r.SMSLimit, at.UnixMilli(), now()); err != nil {
			return err
		}
		if err := t.setActions(business, id, r.Actions); err != nil {
			return err
		}
		return t.note(didAddAlert, business, "alerts", id, "")
	})
}

func (t tx) numberOf(business BusinessID, r Alert) (*string, error) {
	if r.NumberID == "" {
		return nil, nil
	}
	id := clean(r.NumberID)
	return &id, t.mustExist(activeNumber, id, business)
}

func (t tx) setActions(business BusinessID, alert string, all []Action) error {
	if err := t.exec(`DELETE FROM alert_actions WHERE alert_id = ? AND business_id = ?`, alert, business); err != nil {
		return err
	}
	for i, a := range all {
		if err := t.mustExist(`SELECT 1 FROM recipients WHERE id = ? AND business_id = ?`, clean(a.Recipient), business); err != nil {
			return err
		}
		if err := t.exec(`INSERT INTO alert_actions (business_id, alert_id, recipient_id, position, text) VALUES (?, ?, ?, ?, ?)`,
			business, alert, clean(a.Recipient), i, clean(a.Text)); err != nil {
			return err
		}
	}
	return nil
}

const oneAlert = `SELECT 1 FROM alerts WHERE id = ? AND business_id = ?`

// ChangeAlert leaves it on or off. What waited under the old one is not sent.
func (s *Store) ChangeAlert(ctx context.Context, business BusinessID, r Alert) error {
	id := clean(r.ID)
	return s.write(ctx, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		var old string
		if err := t.queryRow(`SELECT name FROM alerts WHERE id = ? AND business_id = ?`, id, business).Scan(&old); err != nil {
			return notFound(err)
		}
		detail, changes := "", []string(nil)
		if clean(r.Name) != old {
			detail, changes = r.Name, []string{newName}
		}
		if err := t.noteNamed(didChangeAlert, business, id, old, detail, changes...); err != nil {
			return err
		}
		number, err := t.numberOf(business, r)
		if err != nil {
			return err
		}
		if err := t.exec(`UPDATE alerts SET name = ?, way = ?, account = ?, number_id = ?, lowest = ?, highest = ?, word = ?, from_hour = ?, to_hour = ?, sms_limit = ?
			WHERE id = ? AND business_id = ?`, clean(r.Name), r.way(), clean(r.Account), number, r.Lowest, r.Highest, clean(r.Word), r.From, r.To, r.SMSLimit, id, business); err != nil {
			return err
		}
		return errors.Join(t.setActions(business, id, r.Actions), t.drop(business, `alert_id = ?`, id))
	})
}

// RemoveAlert forgets what it sent too.
func (s *Store) RemoveAlert(ctx context.Context, business BusinessID, id string) error {
	id = clean(id)
	return s.write(ctx, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		if err := t.mustExist(oneAlert, id, business); err != nil {
			return err
		}
		if err := t.note(didRemoveAlert, business, "alerts", id, ""); err != nil {
			return err
		}
		for _, query := range []string{
			`DELETE FROM alert_messages WHERE alert_id = ? AND business_id = ?`,
			`DELETE FROM alert_actions WHERE alert_id = ? AND business_id = ?`,
			`DELETE FROM alerts WHERE id = ? AND business_id = ?`,
		} {
			if err := t.exec(query, id, business); err != nil {
				return err
			}
		}
		return nil
	})
}

// StartAlert turns it on for payments from now on. Doing it twice is fine. It gives ErrNobody if it has
// no recipient.
func (s *Store) StartAlert(ctx context.Context, business BusinessID, id string, at time.Time) error {
	id = clean(id)
	return s.write(ctx, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		if err := t.mustExist(oneAlert, id, business); err != nil {
			return err
		}
		if err := t.mustExist(`SELECT COUNT(*) FROM alert_actions WHERE alert_id = ? AND business_id = ? HAVING COUNT(*) > 0`, id, business); errors.Is(err, ErrNotFound) {
			return ErrNobody
		} else if err != nil {
			return err
		}
		return t.turn(business, id, didTurnAlertOn, `UPDATE alerts SET paused = '', on_since = ? WHERE paused <> '' AND id = ? AND business_id = ? RETURNING id`, at.UnixMilli())
	})
}

var ErrNobody = errors.New("the alert has no recipient")

func (s *Store) PauseAlert(ctx context.Context, business BusinessID, id string) error {
	id = clean(id)
	return s.write(ctx, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		if err := t.mustExist(oneAlert, id, business); err != nil {
			return err
		}
		return errors.Join(t.turn(business, id, didTurnAlertOff, `UPDATE alerts SET paused = ? WHERE paused = '' AND id = ? AND business_id = ? RETURNING id`, PausedPerson),
			t.drop(business, `alert_id = ?`, id))
	})
}

// turn notes it only if something changed.
func (t tx) turn(business BusinessID, id, action, query string, value any) error {
	var changed string
	switch err := t.queryRow(query, value, id, business).Scan(&changed); {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return err
	}
	return t.note(action, business, "alerts", id, "")
}

// noteForAlerts is all that a payment waits for.
func (t tx) noteForAlerts(business BusinessID, paymentID string, at int64) error {
	return t.exec(`INSERT INTO alert_notes (payment_id, business_id, arrived_at)
		SELECT id, business_id, CAST(? AS BIGINT) FROM payments WHERE id = ? AND business_id = ?
		AND EXISTS (SELECT 1 FROM alerts WHERE business_id = ? AND paused = '')`, at, paymentID, business, business)
}

// AlertWork gets a value when there may be a note to read or a message to send.
func (s *Store) AlertWork() <-chan struct{} { return s.alertWork }

// Note is a payment that no alert has looked at yet.
type Note struct {
	Business  BusinessID
	PaymentID string
	Arrived   time.Time
}

// NextNote is the oldest, or ErrNotFound.
func (s *Store) NextNote(ctx context.Context) (n Note, err error) {
	var at int64
	err = s.queryRow(ctx, `SELECT business_id, payment_id, arrived_at FROM alert_notes ORDER BY arrived_at, payment_id LIMIT 1`).Scan(&n.Business, &n.PaymentID, &at)
	n.Arrived = time.UnixMilli(at).UTC()
	return n, notFound(err)
}

// Message is something that an alert sends about a payment.
type Message struct {
	ID        string
	Business  BusinessID
	AlertID   string
	PaymentID string
	Recipient Recipient
	Text      string
	Parts     int
	Ends      time.Time // too late from then on

	AlertName string // these two only from ClaimMessage
	Sender    string // the name for SMS of this business, or empty for the one in the settings
	Tries     int
}

// MakeMessages puts what the alerts decided about a payment in the queue, in place of its note. An alert
// that was turned off meanwhile makes none.
func (s *Store) MakeMessages(ctx context.Context, business BusinessID, paymentID string, all []Message, at time.Time) error {
	return s.write(ctx, func(t tx) error {
		// Without its note, it was done before.
		var id string
		if err := t.queryRow(`DELETE FROM alert_notes WHERE payment_id = ? AND business_id = ? RETURNING payment_id`, paymentID, business).Scan(&id); err != nil {
			return notFound(err)
		}
		for _, m := range all {
			if err := t.exec(`INSERT INTO alert_messages (id, business_id, alert_id, payment_id, recipient_id, recipient_name, kind, address, text, parts, state, next_at, ends_at, made_at)
				SELECT ?, business_id, id, ?, ?, ?, ?, ?, ?, CAST(? AS INTEGER), ?, CAST(? AS BIGINT), CAST(? AS BIGINT), CAST(? AS BIGINT)
				FROM alerts WHERE id = ? AND business_id = ? AND paused = ''
				ON CONFLICT DO NOTHING`, newID("msg"), paymentID, m.Recipient.ID, m.Recipient.Name, m.Recipient.Kind, m.Recipient.Address, clean(m.Text), m.Parts,
				Waiting, at.UnixMilli(), m.Ends.UnixMilli(), at.UnixMilli(), m.AlertID, business); err != nil {
				return err
			}
		}
		return nil
	})
}

// ClaimMessage marks the next message of a kind as on its way, before it goes out. So a crash can lose
// one, but never sends one twice. It gives ErrNotFound if none is due. Those that are too late, or over
// their alert's limit, are done with here.
func (s *Store) ClaimMessage(ctx context.Context, kind string, at time.Time) (m Message, err error) {
	var gone []BusinessID
	err = s.write(ctx, func(t tx) error {
		m, gone = Message{}, nil
		for range maxGroup { // the other writers wait
			m = Message{}
			var ends int64
			var limit int
			var problem string
			err := t.queryRow(`SELECT m.id, m.business_id, m.alert_id, m.payment_id, m.recipient_id, m.recipient_name, m.kind, m.address, m.text, m.parts, m.ends_at, m.tries, m.problem,
					r.name, r.sms_limit, b.sms_sender
				FROM alert_messages m JOIN alerts r ON r.id = m.alert_id JOIN businesses b ON b.id = m.business_id
				WHERE m.state = ? AND m.kind = ? AND m.next_at <= ? ORDER BY m.next_at, m.made_at, m.id LIMIT 1`, Waiting, kind, at.UnixMilli()).
				Scan(&m.ID, &m.Business, &m.AlertID, &m.PaymentID, &m.Recipient.ID, &m.Recipient.Name, &m.Recipient.Kind, &m.Recipient.Address, &m.Text, &m.Parts, &ends, &m.Tries, &problem,
					&m.AlertName, &limit, &m.Sender)
			if errors.Is(err, sql.ErrNoRows) {
				m = Message{}
				return nil
			}
			if err != nil {
				return err
			}
			m.Ends = time.UnixMilli(ends).UTC()
			no := ""
			if at.UnixMilli() >= ends {
				if no = problem; no == "" {
					no = ProblemLate
				}
			} else if kind == SMS {
				var sent int
				if err := t.queryRow(`SELECT CAST(COALESCE(SUM(parts), 0) AS BIGINT) FROM alert_messages WHERE alert_id = ? AND kind = ? AND day = ?`, m.AlertID, SMS, dayOf(at)).Scan(&sent); err != nil {
					return err
				}
				if sent+m.Parts > limit {
					no = ProblemAlertLimit
				}
			}
			if no == "" {
				return t.exec(`UPDATE alert_messages SET state = ?, day = ?, tries = tries + 1, tried_at = ? WHERE id = ?`, Sending, dayOf(at), at.UnixMilli(), m.ID)
			}
			gone = append(gone, m.Business)
			if err := t.exec(`UPDATE alert_messages SET state = ?, problem = ?, address = '', text = '' WHERE id = ?`, Failed, no, m.ID); err != nil {
				return err
			}
		}
		return nil
	})
	for _, b := range gone {
		s.watching.tell(string(b))
	}
	if err == nil && m.ID == "" {
		if len(gone) == maxGroup {
			return s.ClaimMessage(ctx, kind, at)
		}
		err = ErrNotFound
	}
	return m, err
}

// Attempt is how one try to send a message went.
type Attempt struct {
	State   string // Sent, Unsure or Failed, or Waiting to try again
	Problem string
	Status  int
	NextAt  time.Time // if Waiting
}

// SettleMessage writes down how a try went. Only what may have gone out counts for the alert's limit.
func (s *Store) SettleMessage(ctx context.Context, m Message, a Attempt, at time.Time) error {
	err := s.write(ctx, func(t tx) error {
		query, args := `UPDATE alert_messages SET state = ?, problem = ?, status = ?, next_at = ?`, []any{a.State, a.Problem, a.Status, a.NextAt.UnixMilli()}
		if a.State != Waiting {
			query += `, address = '', text = ''`
		}
		if a.State == Waiting || a.State == Failed {
			query += `, day = ''`
		}
		if err := t.exec(query+` WHERE id = ? AND business_id = ? AND state = ?`, append(args, m.ID, m.Business, Sending)...); err != nil {
			return err
		}
		if a.State == Waiting {
			// It was on its way while the alert was changed or turned off, or its recipient removed.
			return t.exec(`UPDATE alert_messages SET state = ?, problem = ?, address = '', text = '' WHERE id = ? AND business_id = ? AND NOT EXISTS
				(SELECT 1 FROM alert_actions x JOIN alerts r ON r.id = x.alert_id WHERE r.id = alert_messages.alert_id AND r.paused = '' AND x.recipient_id = alert_messages.recipient_id)`,
				Failed, ProblemChanged, m.ID, m.Business)
		}
		if a.State == Sent {
			return t.exec(`UPDATE recipients SET tested_at = ? WHERE id = ? AND business_id = ?`, at.UnixMilli(), m.Recipient.ID, m.Business)
		}
		return nil
	})
	s.watching.tell(string(m.Business))
	return err
}

// NextMessageAt is when the next one of a kind is due, or ErrNotFound.
func (s *Store) NextMessageAt(ctx context.Context, kind string) (time.Time, error) {
	var at *int64
	if err := s.queryRow(ctx, `SELECT MIN(next_at) FROM alert_messages WHERE state = ? AND kind = ?`, Waiting, kind).Scan(&at); err != nil {
		return time.Time{}, err
	}
	return instant(at), notFoundIf(at == nil)
}

// GiveUpOnSending is for when the server starts. What was on its way when it stopped may have been sent.
func (s *Store) GiveUpOnSending(ctx context.Context, problem string) error {
	return s.write(ctx, func(t tx) error {
		return t.exec(`UPDATE alert_messages SET state = ?, problem = ?, address = '', text = '' WHERE state = ?`, Unsure, problem, Sending)
	})
}

// DeleteAlertMessages forgets what was sent before a time.
func (s *Store) DeleteAlertMessages(ctx context.Context, before time.Time) error {
	return s.write(ctx, func(t tx) error {
		return t.exec(`DELETE FROM alert_messages WHERE made_at < ? AND state NOT IN (?, ?)`, before.UnixMilli(), Waiting, Sending)
	})
}

// AlertResult is a payment that fitted an alert, and what was sent about it.
type AlertResult struct {
	Payment  StoredPayment
	Messages []AlertMessage
}

type AlertMessage struct {
	Kind    string
	Name    string // of the recipient, as it was then
	Parts   int
	State   string
	Problem string
	Status  int
	Tried   time.Time
}

// AlertResults lists the newest payments first, or only those with a problem.
func (s *Store) AlertResults(ctx context.Context, business BusinessID, alert string, onlyProblems bool, limit int) ([]AlertResult, error) {
	if _, err := s.Alert(ctx, business, alert); err != nil {
		return nil, err
	}
	only, args := ``, []any{business, clean(alert)}
	if onlyProblems {
		only = ` AND EXISTS (SELECT 1 FROM alert_messages x WHERE x.alert_id = m.alert_id AND x.payment_id = m.payment_id AND x.state IN ('failed', 'unsure'))`
	}
	type row struct {
		p StoredPayment
		m AlertMessage
	}
	rows, err := list(ctx, s, func(r scanner) (v row, err error) {
		var tried *int64
		v.p, err = scanPayment(also{r, []any{&v.m.Kind, &v.m.Name, &v.m.Parts, &v.m.State, &v.m.Problem, &v.m.Status, &tried}})
		v.m.Tried = instant(tried)
		return v, err
	}, `SELECT `+paymentColumns+`, m.kind, m.recipient_name, m.parts, m.state, m.problem, m.status, m.tried_at
		FROM (SELECT m.payment_id, MAX(m.made_at) AS made FROM alert_messages m WHERE m.business_id = ? AND m.alert_id = ?`+only+`
			GROUP BY m.payment_id ORDER BY made DESC, m.payment_id LIMIT ?) f
		JOIN alert_messages m ON m.payment_id = f.payment_id AND m.alert_id = ?
		JOIN payments p ON p.id = m.payment_id JOIN numbers n ON n.id = p.number_id
		WHERE m.business_id = ? ORDER BY f.made DESC, f.payment_id, m.id`, append(args, limit, clean(alert), business)...)
	var out []AlertResult
	for _, v := range rows {
		if len(out) == 0 || out[len(out)-1].Payment.ID != v.p.ID {
			out = append(out, AlertResult{Payment: v.p})
		}
		last := &out[len(out)-1]
		last.Messages = append(last.Messages, v.m)
	}
	return out, err
}
