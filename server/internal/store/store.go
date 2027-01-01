package store

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/davidamunga/pesacast/server/internal/payment"
)

// BusinessID has its own type so that a test can find every method that takes one, and check that
// it keeps businesses apart.
type BusinessID string

type Business struct {
	ID   BusinessID
	Name string
}

// Number is one M-PESA number or till.
type Number struct {
	ID      string
	Name    string
	Phone   string
	Heard   time.Time   // when its phone last made contact, or zero
	Waiting bool        // a phone was given its token and has not made contact yet
	State   *PhoneState // what its phone last said about itself, or nil if it never checks in
}

// PhoneState is what a phone says about itself in a check-in (ADR-0045).
type PhoneState struct {
	Heard    time.Time // when this phone last made contact in any way. Not used when saving
	Battery  *int      // percent, or nil if it did not say
	Charging bool
	Reads    bool // it may read messages
	Unsent   int  // payments that wait on the phone
	Version  string
}

// NewSender holds what a phone or desktop needs to send payments. Token is shown only now: the
// database keeps just its hash.
type NewSender struct {
	ID     string
	Token  string
	Secret string
}

// Credential is what a request to a number's address is checked against.
type Credential struct {
	Business  BusinessID
	SenderID  string
	Secret    string
	MustSign  bool // it has signed before, so its token alone is no longer enough
	tokenHash string
}

func (c Credential) HasToken(token string) bool {
	return subtle.ConstantTimeCompare([]byte(c.tokenHash), []byte(hash(token))) == 1
}

type Payment = payment.Payment

type StoredPayment struct {
	Payment
	ID          string
	NumberID    string
	NumberName  string
	NumberPhone string
	Seq         int64 // counts up by one within a business
}

// Event is one request from a sender.
type Event struct {
	SenderID string
	Source   string // what kind of app it says it is, and which one. Either can be empty
	Device   string
	At       time.Time
	Body     []byte
	Signed   bool
	Problem  string // why the body could not be read in full, if so
	Payments []Payment
}

type Recorded struct {
	ID  string
	New bool // false if it was already stored
}

func (s *Store) CreateBusiness(ctx context.Context, name string) (Business, error) {
	b := Business{BusinessID(newID("biz")), clean(name)}
	return b, s.write(ctx, func(t tx) error {
		if err := t.exec(`INSERT INTO businesses (id, name, created_at) VALUES (?, ?, ?)`, b.ID, b.Name, now()); err != nil {
			return err
		}
		return t.note(didAddBusiness, b.ID, "businesses", string(b.ID), "")
	})
}

func (s *Store) RenameBusiness(ctx context.Context, id BusinessID, name string) error {
	return s.write(ctx, func(t tx) error {
		var old string
		if err := t.queryRow(`SELECT name FROM businesses WHERE id = ?`, id).Scan(&old); err != nil {
			return notFound(err)
		}
		if old == clean(name) {
			return nil
		}
		if err := t.noteNamed(didRenameBusiness, id, string(id), old, name); err != nil {
			return err
		}
		return t.exec(`UPDATE businesses SET name = ? WHERE id = ?`, clean(name), id)
	})
}

// Overview is a business in a list of all of them.
type Overview struct {
	Business
	Color    string // like #007a2c, or empty
	Logo     string // changes with the picture. Empty if there is none
	Numbers  int
	Received int64 // since a time, in M-PESA
	Till     int64 // and in tills. Never added to it, because money can go from one to the other
	Whole    bool  // the person sees every number, also ones that are added later
}

// Overviews lists the businesses that a person sees, with what came in since a time to the numbers
// that they see.
func (s *Store) Overviews(ctx context.Context, p Person, since time.Time) ([]Overview, error) {
	seen, numbers, payments, whole := "", "", "", "1 = 1"
	var who, whoTwice []any
	if p.Role != Owner {
		given := func(id string) string {
			return ` AND (EXISTS (SELECT 1 FROM person_businesses m WHERE m.person_id = ? AND m.business_id = b.id AND m.every_number)
				OR ` + id + ` IN (SELECT number_id FROM person_numbers WHERE person_id = ?))`
		}
		seen = ` WHERE EXISTS (SELECT 1 FROM person_businesses WHERE person_id = ? AND business_id = b.id)`
		numbers, payments = given("numbers.id"), given("payments.number_id")
		whole = `EXISTS (SELECT 1 FROM person_businesses w WHERE w.person_id = ? AND w.business_id = b.id AND w.every_number)`
		who, whoTwice = []any{p.ID}, []any{p.ID, p.ID}
	}
	at := since.UnixMilli()
	args := slices.Concat(whoTwice, []any{received, at, payment.Till}, whoTwice, []any{received, at, payment.Till}, whoTwice, who, who)
	return list(ctx, s, func(r scanner) (o Overview, err error) {
		return o, r.Scan(&o.ID, &o.Name, &o.Color, &o.Logo, &o.Numbers, &o.Received, &o.Till, &o.Whole)
	}, `SELECT b.id, b.name, b.color, COALESCE((SELECT version FROM logos WHERE business_id = b.id), ''),
		(SELECT COUNT(*) FROM numbers WHERE business_id = b.id AND removed_at IS NULL`+numbers+`),
		(SELECT CAST(COALESCE(SUM(amount), 0) AS BIGINT) FROM payments WHERE business_id = b.id AND direction = ? AND time >= ? AND account <> ?`+payments+`),
		(SELECT CAST(COALESCE(SUM(amount), 0) AS BIGINT) FROM payments WHERE business_id = b.id AND direction = ? AND time >= ? AND account = ?`+payments+`), `+whole+`
		FROM businesses b`+seen+` ORDER BY b.created_at, b.id`, args...)
}

func (s *Store) Businesses(ctx context.Context) ([]Business, error) {
	return list(ctx, s, func(r scanner) (b Business, err error) {
		return b, r.Scan(&b.ID, &b.Name)
	}, `SELECT id, name FROM businesses ORDER BY created_at, id`)
}

// Business finds one by its id.
func (s *Store) Business(ctx context.Context, id BusinessID) (b Business, err error) {
	err = s.queryRow(ctx, `SELECT id, name FROM businesses WHERE id = ?`, clean(string(id))).Scan(&b.ID, &b.Name)
	return b, notFound(err)
}

func (s *Store) AddNumber(ctx context.Context, business BusinessID, name, phone string) (Number, error) {
	n := Number{ID: newID("num"), Name: clean(name), Phone: clean(phone)}
	return n, s.write(ctx, func(t tx) error {
		if err := t.mustExist(`SELECT 1 FROM businesses WHERE id = ?`, business); err != nil {
			return err
		}
		if err := t.exec(`INSERT INTO numbers (id, business_id, name, phone, created_at) VALUES (?, ?, ?, ?, ?)`,
			n.ID, business, n.Name, n.Phone, now()); err != nil {
			return err
		}
		return t.note(didAddNumber, business, "numbers", n.ID, "")
	})
}

// Numbers leaves out removed ones.
func (s *Store) Numbers(ctx context.Context, business BusinessID) ([]Number, error) {
	return list(ctx, s, scanNumber, selectNumbers+`ORDER BY numbers.created_at, numbers.id`, business)
}

// Number finds one by its id, unless it was removed.
func (s *Store) Number(ctx context.Context, business BusinessID, id string) (Number, error) {
	n, err := scanNumber(s.queryRow(ctx, selectNumbers+`AND numbers.id = ?`, business, clean(id)))
	return n, notFound(err)
}

const selectNumbers = `SELECT numbers.id, numbers.name, numbers.phone, (SELECT MAX(last_heard_at) FROM senders WHERE number_id = numbers.id),
	EXISTS (SELECT 1 FROM senders WHERE number_id = numbers.id AND revoked_at IS NULL AND last_heard_at IS NULL),
	p.last_heard_at, p.battery, p.charging, p.reads_messages, p.unsent, p.app_version
	FROM numbers LEFT JOIN senders p ON p.id = (SELECT id FROM senders
		WHERE number_id = numbers.id AND revoked_at IS NULL AND checked_in_at IS NOT NULL ORDER BY checked_in_at DESC, id LIMIT 1)
	WHERE numbers.business_id = ? AND numbers.removed_at IS NULL `

func scanNumber(r scanner) (n Number, err error) {
	var heard, phoneHeard *int64
	var p PhoneState
	var charging, reads *bool
	var unsent *int
	var version *string
	if err = r.Scan(&n.ID, &n.Name, &n.Phone, &heard, &n.Waiting, &phoneHeard, &p.Battery, &charging, &reads, &unsent, &version); err != nil {
		return n, err
	}
	if heard != nil {
		n.Heard = time.UnixMilli(*heard).UTC()
	}
	if phoneHeard != nil && charging != nil && reads != nil && unsent != nil && version != nil {
		p.Heard, p.Charging, p.Reads, p.Unsent, p.Version = time.UnixMilli(*phoneHeard).UTC(), *charging, *reads, *unsent, *version
		n.State = &p
	}
	return n, nil
}

const activeNumber = `SELECT 1 FROM numbers WHERE id = ? AND business_id = ? AND removed_at IS NULL`

func (s *Store) ChangeNumber(ctx context.Context, business BusinessID, id, name, phone string) error {
	id, name, phone = clean(id), clean(name), clean(phone)
	return s.write(ctx, func(t tx) error {
		var oldName, oldPhone, detail string
		if err := t.queryRow(`SELECT name, phone FROM numbers WHERE id = ? AND business_id = ? AND removed_at IS NULL`, id, business).Scan(&oldName, &oldPhone); err != nil {
			return notFound(err)
		}
		var changes []string
		if name != oldName {
			detail, changes = name, append(changes, newName)
		}
		if phone != oldPhone {
			changes = append(changes, newPhone)
		}
		if len(changes) == 0 {
			return nil
		}
		if err := t.noteNamed(didChangeNumber, business, id, oldName, detail, changes...); err != nil {
			return err
		}
		return t.exec(`UPDATE numbers SET name = ?, phone = ? WHERE id = ? AND business_id = ?`, name, phone, id, business)
	})
}

// RemoveNumber stops its phones for good. Its payments stay.
func (s *Store) RemoveNumber(ctx context.Context, business BusinessID, id string) error {
	return s.write(ctx, func(t tx) error {
		if err := t.mustExist(activeNumber, clean(id), business); err != nil {
			return err
		}
		if err := t.exec(`UPDATE senders SET revoked_at = ? WHERE number_id = ? AND business_id = ? AND revoked_at IS NULL`, now(), clean(id), business); err != nil {
			return err
		}
		if err := t.note(didRemoveNumber, business, "numbers", clean(id), ""); err != nil {
			return err
		}
		return t.exec(`UPDATE numbers SET removed_at = ? WHERE id = ? AND business_id = ?`, now(), clean(id), business)
	})
}

// AddSender lets one more phone or desktop send a number's payments. It is part of adding a number,
// which is what the activity log says.
func (s *Store) AddSender(ctx context.Context, business BusinessID, numberID string) (NewSender, error) {
	return s.addSender(ctx, business, numberID, false)
}

// ReplaceSender is for a new phone. The old one goes on until the new one makes contact, so a
// replacement that is never finished loses nothing. One that was started before ends now.
func (s *Store) ReplaceSender(ctx context.Context, business BusinessID, numberID string) (NewSender, error) {
	return s.addSender(ctx, business, numberID, true)
}

func (s *Store) addSender(ctx context.Context, business BusinessID, numberID string, replaces bool) (NewSender, error) {
	numberID = clean(numberID)
	n := NewSender{ID: newID("snd"), Token: newID("pct"), Secret: newID("pcs")}
	err := s.write(ctx, func(t tx) error {
		if err := t.mustExist(activeNumber, numberID, business); err != nil {
			return err
		}
		if replaces {
			if err := t.exec(`UPDATE senders SET revoked_at = ? WHERE number_id = ? AND business_id = ? AND revoked_at IS NULL AND last_heard_at IS NULL`,
				now(), numberID, business); err != nil {
				return err
			}
			if err := t.note(didReplacePhone, business, "numbers", numberID, ""); err != nil {
				return err
			}
		}
		return t.exec(`INSERT INTO senders (id, business_id, number_id, token_hash, sealed_secret, must_sign, created_at, replaces, added_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			n.ID, business, numberID, hash(n.Token), s.key.Seal("sender:"+n.ID, n.Secret), false, now(), replaces, t.by.ID)
	})
	if err != nil {
		return NewSender{}, err
	}
	return n, nil
}

// RevokeSender stops a sender for good. Doing it twice is fine.
func (s *Store) RevokeSender(ctx context.Context, business BusinessID, senderID string) error {
	return s.write(ctx, func(t tx) error {
		if err := t.mustExist(`SELECT 1 FROM senders WHERE id = ? AND business_id = ?`, senderID, business); err != nil {
			return err
		}
		return t.exec(`UPDATE senders SET revoked_at = ? WHERE id = ? AND business_id = ? AND revoked_at IS NULL`, now(), senderID, business)
	})
}

// Credentials finds who may send to a number's address. It takes no business because a request does
// not say which one it is for: that is learned here, from the sender that matches.
func (s *Store) Credentials(ctx context.Context, numberID string) ([]Credential, error) {
	return list(ctx, s, func(r scanner) (c Credential, err error) {
		var sealed string
		if err := r.Scan(&c.Business, &c.SenderID, &c.tokenHash, &sealed, &c.MustSign); err != nil {
			return c, err
		}
		c.Secret, err = s.key.Open("sender:"+c.SenderID, sealed)
		return c, err
	}, `SELECT s.business_id, s.id, s.token_hash, s.sealed_secret, s.must_sign
		FROM senders s JOIN numbers n ON n.id = s.number_id
		WHERE s.number_id = ? AND s.revoked_at IS NULL AND n.removed_at IS NULL
		ORDER BY s.created_at, s.id`, clean(numberID))
}

// Heard notes that a sender made contact without a payment.
func (s *Store) Heard(ctx context.Context, business BusinessID, senderID string, at time.Time, signed bool) error {
	err := s.write(ctx, func(t tx) error {
		_, err := t.heard(business, senderID, at.UnixMilli(), signed)
		return err
	})
	if err == nil {
		s.watching.tell(string(business))
	}
	return err
}

// CheckIn notes that a phone is on, and what it said about itself.
func (s *Store) CheckIn(ctx context.Context, business BusinessID, senderID string, at time.Time, signed bool, p PhoneState) error {
	err := s.write(ctx, func(t tx) error {
		if _, err := t.heard(business, senderID, at.UnixMilli(), signed); err != nil {
			return err
		}
		return t.exec(`UPDATE senders SET checked_in_at = ?, battery = ?, charging = ?, reads_messages = ?, unsent = ?, app_version = ? WHERE id = ? AND business_id = ?`,
			at.UnixMilli(), p.Battery, p.Charging, p.Reads, p.Unsent, clean(p.Version), senderID, business)
	})
	if err == nil {
		s.watching.tell(string(business))
	}
	return err
}

// heard also checks again that the sender may send: it may have been revoked since its request was
// checked.
func (t tx) heard(business BusinessID, senderID string, at int64, signed bool) (numberID string, err error) {
	var replaces bool
	err = t.queryRow(`UPDATE senders SET last_heard_at = ?, must_sign = (must_sign OR ?)
		WHERE id = ? AND business_id = ? AND revoked_at IS NULL RETURNING number_id, replaces`,
		at, signed, senderID, business).Scan(&numberID, &replaces)
	if err != nil || !replaces {
		return numberID, notFound(err)
	}
	if err := t.exec(`UPDATE senders SET revoked_at = ? WHERE number_id = ? AND business_id = ? AND id <> ? AND revoked_at IS NULL`,
		at, numberID, business, senderID); err != nil {
		return "", err
	}
	return numberID, t.exec(`UPDATE senders SET replaces = ? WHERE id = ? AND business_id = ?`, false, senderID, business)
}

// Record stores a request and its payments together, or nothing. A payment that is already stored,
// from this sender or another, is not stored again. The results are in the order of e.Payments.
func (s *Store) Record(ctx context.Context, business BusinessID, e Event) ([]Recorded, error) {
	if s.visiting {
		return nil, ErrInUse // recordPayment relies on being the only one
	}
	var out []Recorded
	err := s.write(ctx, func(t tx) error {
		out = nil
		at := e.At.UnixMilli()
		numberID, err := t.heard(business, e.SenderID, at, e.Signed)
		if err != nil {
			return err
		}
		if e.Source != "" || e.Device != "" {
			if err := t.exec(`UPDATE senders SET source = ?, device = ? WHERE id = ? AND business_id = ?`,
				clean(e.Source), clean(e.Device), e.SenderID, business); err != nil {
				return err
			}
		}
		body := e.Body
		if body == nil {
			body = []byte{}
		}
		var problem *string
		if e.Problem != "" {
			problem = &e.Problem
		}
		if err := t.exec(`INSERT INTO raw_events (id, business_id, sender_id, received_at, body, problem) VALUES (?, ?, ?, ?, ?, ?)`,
			newID("evt"), business, e.SenderID, at, body, problem); err != nil {
			return err
		}
		for _, p := range e.Payments {
			r, err := t.recordPayment(business, numberID, p)
			if err != nil {
				return err
			}
			if err := t.exec(`INSERT INTO payment_sources (business_id, payment_id, sender_id, received_at)
				VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`, business, r.ID, e.SenderID, at); err != nil {
				return err
			}
			// After its source, so that a webhook can say who sent it.
			if r.New {
				if err := errors.Join(t.queue(business, numberID, r.ID, p.Direction), t.noteForAlerts(business, r.ID, at)); err != nil {
					return err
				}
			}
			out = append(out, r)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Also if nothing was new. The first try may have been saved after its sender stopped waiting.
	s.watching.tell(string(business))
	s.wake()
	return out, nil
}

// recordPayment can look first and insert after, because only one writer exists. The unique key in
// the table is the safety net.
func (t tx) recordPayment(business BusinessID, numberID string, p Payment) (Recorded, error) {
	ref, party, when := clean(p.Ref), clean(p.Party), p.Time.UnixMilli()
	var id string
	err := t.queryRow(`SELECT id FROM payments WHERE business_id = ? AND ref = ? AND time = ? AND direction = ?`,
		business, ref, when, clean(p.Direction)).Scan(&id)
	if err == nil {
		return Recorded{ID: id}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Recorded{}, err
	}
	// Raised in the same transaction as the payment, so reading "everything after 41" never skips one.
	var seq int64
	if err := t.queryRow(`UPDATE businesses SET last_seq = last_seq + 1 WHERE id = ? RETURNING last_seq`, business).Scan(&seq); err != nil {
		return Recorded{}, err
	}
	id = newID("pay")
	return Recorded{id, true}, t.exec(`INSERT INTO payments
		(id, business_id, number_id, seq, ref, time, direction, account, type, currency, amount, party, balance, cost, search, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, business, numberID, seq, ref, when, clean(p.Direction), cmp.Or(clean(p.Account), payment.MPESA), clean(p.Type), clean(p.Currency), p.Amount, party,
		p.Balance, p.Cost, strings.ToLower(party+" "+ref), now())
}

// PaymentsAfter lists payments in the order they were stored, starting after seq.
func (s *Store) PaymentsAfter(ctx context.Context, business BusinessID, seq int64, limit int) ([]StoredPayment, error) {
	return list(ctx, s, scanPayment, selectPayments+`AND p.seq > ? ORDER BY p.seq LIMIT ?`, business, seq, limit)
}

// DeleteRawEvents removes the messages received before a time. Their payments stay.
func (s *Store) DeleteRawEvents(ctx context.Context, before time.Time) error {
	return s.write(ctx, func(t tx) error {
		return t.exec(`DELETE FROM raw_events WHERE received_at < ?`, before.UnixMilli())
	})
}

func (t tx) mustExist(query string, args ...any) error {
	var one int
	return notFound(t.queryRow(query, args...).Scan(&one))
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// newID is random, so an id cannot be guessed or tell how many there are.
func newID(prefix string) string { return prefix + "_" + strings.ToLower(rand.Text()) }

func hash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func now() int64 { return time.Now().UnixMilli() }

// clean removes what Postgres refuses in text. Without it, one odd character in a payment would fail
// every time, and the phone would keep sending it with all later payments waiting behind.
func clean(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "")
}
