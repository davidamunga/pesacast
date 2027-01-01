package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Why a webhook is paused. Payments keep queueing for it.
const (
	PausedNew      = "new"      // it has not passed a test yet, or its address or secret changed
	PausedPerson   = "person"   // someone paused it
	PausedRefused  = "refused"  // the system refused our signature
	PausedGaveUp   = "gave_up"  // it could not be reached for a day
	PausedRestored = "restored" // the server was restored from a backup
)

const (
	Waiting   = "waiting"
	Delivered = "delivered"
	Failed    = "failed" // the system can never take this payment
)

// ErrNoSecret is for a webhook whose secret was lost with the server's key.
var ErrNoSecret = errors.New("the webhook has no signing secret")

// Webhook sends payments to someone's own system.
type Webhook struct {
	ID   string
	Name string
	Access
	Created time.Time

	URL          string
	Paused       string // one of the constants above, or empty
	Problem      string // why the last try failed, or empty
	Status       int    // what the last failed try was answered, or 0
	Tries        int    // that failed in a row
	FailingSince time.Time
	NextAt       time.Time // of the next try, if it is failing
	DeliveredAt  time.Time // of the last payment that arrived
	Waiting      int       // payments
	Failed       int
	HasSecret    bool
}

const (
	webhookColumns = `SELECT ` + selectSubscriber + `, w.url, w.paused, w.problem, w.status, w.tries, w.failing_since, w.next_at, w.delivered_at, w.sealed_secret, `
	fromWebhooks   = ` FROM webhooks w JOIN subscribers s ON s.id = w.id WHERE w.business_id = ? `

	selectWebhooks = webhookColumns + `
	(SELECT COUNT(*) FROM deliveries d WHERE d.webhook_id = w.id AND d.state = 'waiting'),
	(SELECT COUNT(*) FROM deliveries d WHERE d.webhook_id = w.id AND d.state = 'failed')` + fromWebhooks
	// Counting reads everything that waits, which is too much to do again for each payment that is sent.
	selectUncounted = webhookColumns + `0, 0` + fromWebhooks
)

func scanWebhook(r scanner) (w Webhook, sealed string, err error) {
	var created, next int64
	var failing, delivered *int64
	err = r.Scan(&w.ID, &w.Name, &w.EveryNumber, &w.Account, &w.MoneyOut, &w.Balances, &created, &w.URL, &w.Paused, &w.Problem, &w.Status, &w.Tries,
		&failing, &next, &delivered, &sealed, &w.Waiting, &w.Failed)
	w.Created = time.UnixMilli(created).UTC()
	w.FailingSince, w.DeliveredAt = instant(failing), instant(delivered)
	if w.Tries > 0 {
		w.NextAt = time.UnixMilli(next).UTC()
	}
	w.HasSecret = sealed != ""
	return w, sealed, err
}

func (s *Store) Webhooks(ctx context.Context, business BusinessID) ([]Webhook, error) {
	all, err := list(ctx, s, func(r scanner) (Webhook, error) {
		w, _, err := scanWebhook(r)
		return w, err
	}, selectWebhooks+`ORDER BY s.created_at, s.id`, business)
	if err != nil {
		return nil, err
	}
	of := map[string]*Access{}
	for i := range all {
		of[all[i].ID] = &all[i].Access
	}
	return all, s.fillNumbers(ctx, business, of)
}

func (s *Store) Webhook(ctx context.Context, business BusinessID, id string) (Webhook, error) {
	w, _, err := s.webhook(ctx, selectWebhooks, business, id)
	return w, err
}

func (s *Store) webhook(ctx context.Context, query string, business BusinessID, id string) (w Webhook, sealed string, err error) {
	w, sealed, err = scanWebhook(s.queryRow(ctx, query+`AND w.id = ?`, business, clean(id)))
	if err != nil {
		return w, "", notFound(err)
	}
	return w, sealed, s.fillNumbers(ctx, business, map[string]*Access{w.ID: &w.Access})
}

// AddWebhook makes one that waits for its first test. The secret is shown only now.
func (s *Store) AddWebhook(ctx context.Context, business BusinessID, name, url string, a Access) (id, signing string, err error) {
	id, signing = newID("whk"), newID("whs")
	err = s.write(ctx, func(t tx) error {
		if err := t.addSubscriber(business, id, kindWebhook, name, a); err != nil {
			return err
		}
		if err := t.exec(`INSERT INTO webhooks (id, business_id, url, sealed_secret, paused) VALUES (?, ?, ?, ?, ?)`,
			id, business, clean(url), s.key.Seal("webhook:"+id, signing), PausedNew); err != nil {
			return err
		}
		return t.note(didAddWebhook, business, "subscribers", id, "", a.sees()...)
	})
	if err != nil {
		return "", "", err
	}
	return id, signing, nil
}

const oneWebhook = `SELECT 1 FROM webhooks WHERE id = ? AND business_id = ?`

// ChangeWebhook pauses it if the address is new, until that passes a test. Payments that it may no
// longer have leave its queue.
func (s *Store) ChangeWebhook(ctx context.Context, business BusinessID, id, name, url string, a Access) error {
	id, url = clean(id), clean(url)
	return s.write(ctx, func(t tx) error {
		// Not the address itself: people put secrets in them.
		action := didRedirectWebhook
		switch err := t.mustExist(oneWebhook+` AND url = ?`, id, business, url); {
		case err == nil:
			action = didChangeWebhook
		case !errors.Is(err, ErrNotFound):
			return err
		}
		if err := t.mustExist(oneWebhook, id, business); err != nil {
			return err
		}
		oldName, old, err := t.accessOf(business, id)
		if err != nil {
			return err
		}
		if err := t.exec(`UPDATE subscribers SET name = ?, every_number = ?, account = ?, money_out = ?, balances = ? WHERE id = ? AND business_id = ?`,
			clean(name), a.EveryNumber, clean(a.Account), a.MoneyOut, a.Balances, id, business); err != nil {
			return err
		}
		if err := t.setNumbers(business, id, a); err != nil {
			return err
		}
		changedName, next, err := t.accessOf(business, id)
		if err != nil {
			return err
		}
		detail, changes := "", next.since(old)
		if changedName != oldName {
			detail, changes = changedName, append(changes, newName)
		}
		if action == didRedirectWebhook || len(changes) > 0 {
			if err := t.noteNamed(action, business, id, oldName, detail, changes...); err != nil {
				return err
			}
		}
		if !a.MoneyOut {
			if err := t.exec(leaveQueue+` AND direction <> ?)`, id, business, received); err != nil {
				return err
			}
		}
		if a.Account != "" {
			if err := t.exec(leaveQueue+` AND account <> ?)`, id, business, clean(a.Account)); err != nil {
				return err
			}
		}
		if !a.EveryNumber {
			if err := t.exec(leaveQueue+` AND number_id NOT IN (SELECT number_id FROM subscriber_numbers WHERE subscriber_id = ?))`, id, business, id); err != nil {
				return err
			}
		}
		return t.exec(`UPDATE webhooks SET url = ?, paused = ?, problem = '', status = 0, tries = 0, failing_since = NULL, next_at = 0
			WHERE id = ? AND business_id = ? AND url <> ?`, url, PausedNew, id, business, url)
	})
}

const leaveQueue = `DELETE FROM deliveries WHERE webhook_id = ? AND state <> 'delivered'
	AND payment_id IN (SELECT id FROM payments WHERE business_id = ?`

// NewWebhookSecret pauses it too, so that nothing is refused while the system still has the old one.
func (s *Store) NewWebhookSecret(ctx context.Context, business BusinessID, id string) (signing string, err error) {
	id, signing = clean(id), newID("whs")
	err = s.write(ctx, func(t tx) error {
		if err := t.mustExist(oneWebhook, id, business); err != nil {
			return err
		}
		if err := t.note(didReplaceSecret, business, "subscribers", id, ""); err != nil {
			return err
		}
		return t.exec(`UPDATE webhooks SET sealed_secret = ?, paused = ? WHERE id = ? AND business_id = ?`,
			s.key.Seal("webhook:"+id, signing), PausedNew, id, business)
	})
	if err != nil {
		return "", err
	}
	return signing, nil
}

func (s *Store) RemoveWebhook(ctx context.Context, business BusinessID, id string) error {
	return s.write(ctx, func(t tx) error { return t.removeSubscriber(business, clean(id), kindWebhook) })
}

func (s *Store) PauseWebhook(ctx context.Context, business BusinessID, id string) error {
	return s.write(ctx, func(t tx) error {
		if err := t.mustExist(oneWebhook, clean(id), business); err != nil {
			return err
		}
		// One that already waits for something else keeps saying what.
		var paused string
		err := t.queryRow(`UPDATE webhooks SET paused = ? WHERE id = ? AND business_id = ? AND paused = '' RETURNING id`, PausedPerson, clean(id), business).Scan(&paused)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return t.note(didPauseWebhook, business, "subscribers", paused, "")
	})
}

// StartWebhook sends what is waiting, now. url is the address that passed the test, so that one
// changed in the meantime is not started.
func (s *Store) StartWebhook(ctx context.Context, business BusinessID, id, url string) error {
	err := s.write(ctx, func(t tx) error {
		if err := t.mustExist(oneWebhook+` AND url = ?`, clean(id), business, url); err != nil {
			return err
		}
		if err := t.note(didStartWebhook, business, "subscribers", clean(id), ""); err != nil {
			return err
		}
		return t.exec(`UPDATE webhooks SET paused = '', problem = '', status = 0, tries = 0, failing_since = NULL, next_at = 0
			WHERE id = ? AND business_id = ?`, clean(id), business)
	})
	s.wake()
	return err
}

// queue adds a delivery for each webhook that gets this payment.
func (t tx) queue(business BusinessID, numberID, paymentID, direction string) error {
	query := `INSERT INTO deliveries (business_id, webhook_id, payment_id, seq, state)
		SELECT p.business_id, s.id, p.id, p.seq, 'waiting' FROM payments p JOIN subscribers s ON s.business_id = p.business_id
		WHERE p.id = ? AND p.business_id = ? AND s.kind = ?
		AND s.account IN ('', p.account)
		AND (s.every_number = ? OR EXISTS (SELECT 1 FROM subscriber_numbers n WHERE n.subscriber_id = s.id AND n.number_id = ?))`
	args := []any{paymentID, business, kindWebhook, true, numberID}
	if direction != received {
		query += ` AND s.money_out = ?`
		args = append(args, true)
	}
	return t.exec(query, args...)
}

// Outbox gets a value when there may be something to deliver. Several can come as one.
func (s *Store) Outbox() <-chan struct{} { return s.outbox }

func (s *Store) wake() {
	for _, c := range []chan struct{}{s.outbox, s.alertWork} {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

// Due is a webhook with payments to send.
type Due struct {
	Business BusinessID
	ID       string
	At       time.Time // not before
}

// DueWebhooks lists those that are not paused, the soonest first.
func (s *Store) DueWebhooks(ctx context.Context) ([]Due, error) {
	return list(ctx, s, func(r scanner) (d Due, err error) {
		var at int64
		err = r.Scan(&d.Business, &d.ID, &at)
		d.At = time.UnixMilli(at)
		return d, err
	}, `SELECT business_id, id, next_at FROM webhooks w WHERE paused = ''
		AND EXISTS (SELECT 1 FROM deliveries d WHERE d.webhook_id = w.id AND d.state = 'waiting') ORDER BY next_at, id`)
}

// Target is a webhook with what is needed to send to it.
type Target struct {
	Webhook  // without how many wait or failed
	Business Business
	Secret   string
}

func (s *Store) Target(ctx context.Context, business BusinessID, id string) (t Target, err error) {
	var sealed string
	if t.Webhook, sealed, err = s.webhook(ctx, selectUncounted, business, id); err != nil {
		return t, err
	}
	if sealed == "" {
		return t, ErrNoSecret
	}
	if t.Secret, err = s.key.Open("webhook:"+t.ID, sealed); err != nil {
		return t, err
	}
	t.Business, err = s.Business(ctx, business)
	return t, err
}

// Outgoing is a payment on its way to a webhook.
type Outgoing struct {
	StoredPayment
	Source string // of the first phone or desktop that reported it
	Device string
}

// NextOutgoing is the oldest payment that waits, or ErrNotFound.
func (s *Store) NextOutgoing(ctx context.Context, business BusinessID, webhook string) (o Outgoing, err error) {
	var paymentID string
	if err := s.queryRow(ctx, `SELECT payment_id FROM deliveries WHERE business_id = ? AND webhook_id = ? AND state = 'waiting' ORDER BY seq LIMIT 1`,
		business, webhook).Scan(&paymentID); err != nil {
		return o, notFound(err)
	}
	if o.StoredPayment, err = s.Payment(ctx, business, FullView(), paymentID); err != nil {
		return o, err
	}
	var sender string
	err = s.queryRow(ctx, `SELECT s.id, s.source, s.device FROM payment_sources x JOIN senders s ON s.id = x.sender_id
		WHERE x.payment_id = ? AND x.business_id = ? ORDER BY x.received_at, s.id LIMIT 1`, paymentID, business).Scan(&sender, &o.Source, &o.Device)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	if o.Source == "" { // it was stored before the server kept this
		o.Source = "android"
	}
	if o.Device == "" {
		o.Device = sender
	}
	return o, err
}

// Outcome is how one try went.
type Outcome struct {
	At      time.Time
	State   string // Waiting to try again
	Status  int
	Problem string
	NextAt  time.Time // if Waiting
	Pause   string    // why to stop, or empty
}

// Settle writes down how a try went. It changes nothing of a webhook that was removed or changed
// while the try was going on, but a payment that arrived has arrived.
func (s *Store) Settle(ctx context.Context, business BusinessID, tried Webhook, paymentID string, o Outcome) error {
	at := o.At.UnixMilli()
	err := s.write(ctx, func(t tx) error {
		if err := t.exec(`UPDATE deliveries SET state = ?, tries = tries + 1, status = ?, problem = ?, tried_at = ?
			WHERE webhook_id = ? AND payment_id = ? AND business_id = ?`, o.State, o.Status, o.Problem, at, tried.ID, paymentID, business); err != nil {
			return err
		}
		if o.State != Waiting {
			// It answered, so it can be reached.
			query, args := `UPDATE webhooks SET problem = '', status = 0, tries = 0, failing_since = NULL, next_at = 0`, []any{}
			if o.State == Delivered {
				query += `, delivered_at = ?`
				args = append(args, at)
			}
			return t.exec(query+` WHERE id = ? AND business_id = ? AND url = ?`, append(args, tried.ID, business, tried.URL)...)
		}
		return t.exec(`UPDATE webhooks SET problem = ?, status = ?, tries = tries + 1, failing_since = COALESCE(failing_since, ?), next_at = ?,
			paused = ? WHERE id = ? AND business_id = ? AND url = ? AND paused = ''`,
			o.Problem, o.Status, at, o.NextAt.UnixMilli(), o.Pause, tried.ID, business, tried.URL)
	})
	if err == nil {
		s.watching.tell(string(business))
	}
	return err
}

// Delivery is one payment for one webhook.
type Delivery struct {
	Payment StoredPayment
	State   string
	Tries   int
	Status  int
	Problem string
	TriedAt time.Time
}

// Deliveries lists the newest payments first, or only those that failed.
func (s *Store) Deliveries(ctx context.Context, business BusinessID, webhook string, onlyFailed bool, limit int) ([]Delivery, error) {
	if _, err := s.Webhook(ctx, business, webhook); err != nil {
		return nil, err
	}
	query := `SELECT ` + paymentColumns + `,
		d.state, d.tries, d.status, d.problem, d.tried_at
		FROM deliveries d JOIN payments p ON p.id = d.payment_id JOIN numbers n ON n.id = p.number_id
		WHERE d.business_id = ? AND d.webhook_id = ?`
	if onlyFailed {
		query += ` AND d.state = 'failed'`
	}
	return list(ctx, s, func(r scanner) (d Delivery, err error) {
		var tried *int64
		d.Payment, err = scanPayment(also{r, []any{&d.State, &d.Tries, &d.Status, &d.Problem, &tried}})
		d.TriedAt = instant(tried)
		return d, err
	}, query+` ORDER BY d.seq DESC LIMIT ?`, business, clean(webhook), limit)
}

// also reads more columns after those that a scan function knows.
type also struct {
	scanner
	more []any
}

func (a also) Scan(into ...any) error { return a.scanner.Scan(append(into, a.more...)...) }

// SendAgain queues a payment once more, or every one that failed if paymentID is empty.
func (s *Store) SendAgain(ctx context.Context, business BusinessID, webhook, paymentID string) error {
	webhook, paymentID = clean(webhook), clean(paymentID)
	err := s.write(ctx, func(t tx) error {
		if paymentID == "" {
			if err := t.mustExist(oneWebhook, webhook, business); err != nil {
				return err
			}
			if err := t.note(didSendAgain, business, "subscribers", webhook, ""); err != nil {
				return err
			}
			return t.exec(`UPDATE deliveries SET state = 'waiting' WHERE webhook_id = ? AND business_id = ? AND state = 'failed'`, webhook, business)
		}
		// What it gets may have changed since it got this one.
		if err := t.mustExist(`SELECT 1 FROM deliveries d JOIN payments p ON p.id = d.payment_id JOIN subscribers s ON s.id = d.webhook_id
			WHERE d.webhook_id = ? AND d.payment_id = ? AND d.business_id = ? AND (s.money_out = ? OR p.direction = ?)
			AND s.account IN ('', p.account)
			AND (s.every_number = ? OR p.number_id IN (SELECT number_id FROM subscriber_numbers WHERE subscriber_id = ?))`,
			webhook, paymentID, business, true, received, true, webhook); err != nil {
			return err
		}
		if err := t.note(didSendAgain, business, "subscribers", webhook, ""); err != nil {
			return err
		}
		return t.exec(`UPDATE deliveries SET state = 'waiting' WHERE webhook_id = ? AND payment_id = ? AND business_id = ?`, webhook, paymentID, business)
	})
	if err == nil {
		s.watching.tell(string(business))
		s.wake()
	}
	return err
}
