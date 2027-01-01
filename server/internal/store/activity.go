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

// The activity log says who did what, and when. An entry is written in the same transaction as the
// change it is about, so there is never one without the other. Nothing here changes or deletes an
// entry. It never holds an email, a customer, an amount or a secret. See ADR-0038.

// Every action, as it is in docs/openapi/pesacast-server.yaml. The pages have words for each.
const (
	didSetUp               = "server.set_up"
	didRestore             = "server.restored"
	didChangeAddress       = "server.address_changed"
	didTurnUpdatesOn       = "server.updates_on"
	didTurnUpdatesOff      = "server.updates_off"
	didNeedSecond          = "server.second_step_needed"
	didMakeSecondOptional  = "server.second_step_optional"
	didChangeSignIns       = "server.sign_ins_changed"
	didSetUpEmail          = "server.email_set_up"
	didChangeEmailSettings = "server.email_changed"
	didTestEmail           = "server.email_tested"
	didTurnEmailOff        = "server.email_off"
	didSetUpSMS            = "server.sms_set_up"
	didChangeSMS           = "server.sms_changed"
	didTestSMS             = "server.sms_tested"
	didChangeSMSLimit      = "server.sms_limit_changed"
	didTurnSMSOff          = "server.sms_off"
	didDownload            = "backup.downloaded"
	didSignIn              = "person.signed_in"
	didFailToSignIn        = "person.sign_in_failed"
	didFailToConfirm       = "person.password_wrong"
	didEndSession          = "person.session_ended"
	didRenamePerson        = "person.renamed"
	didChangeEmail         = "person.email_changed"
	didChangePassword      = "person.password_changed"
	didMakeResetLink       = "person.reset_link_made"
	didResetPassword       = "person.password_reset"
	didTurnTwoStepOn       = "person.two_step_on"
	didTurnTwoStepOff      = "person.two_step_off"
	didMoveTwoStep         = "person.two_step_moved" // to another app
	didMakeCodes           = "person.recovery_codes_made"
	didUseCode             = "person.recovery_code_used"
	didFailCode            = "person.code_wrong"
	didAddPasskey          = "person.passkey_added"
	didRemovePasskey       = "person.passkey_removed"
	didResetSecond         = "person.second_step_reset"
	didInvite              = "person.invited"
	didRemoveInvite        = "person.invite_removed"
	didJoin                = "person.joined"
	didChangePerson        = "person.access_changed"
	didSignOutPerson       = "person.signed_out"
	didRemovePerson        = "person.removed"
	didAddBusiness         = "business.added"
	didRenameBusiness      = "business.renamed"
	didChangeLook          = "business.look_changed"
	didChangeSMSSender     = "business.sms_sender_changed"
	didExport              = "business.payments_exported"
	didAddNumber           = "number.added"
	didChangeNumber        = "number.changed"
	didRemoveNumber        = "number.removed"
	didReplacePhone        = "number.phone_replaced"
	didAddKey              = "key.added"
	didRemoveKey           = "key.removed"
	didAddWebhook          = "webhook.added"
	didChangeWebhook       = "webhook.changed"
	didRedirectWebhook     = "webhook.redirected" // its payments go to another address
	didRemoveWebhook       = "webhook.removed"
	didReplaceSecret       = "webhook.secret_replaced"
	didStartWebhook        = "webhook.started"
	didPauseWebhook        = "webhook.paused"
	didSendAgain           = "webhook.sent_again"
	didAddAlert            = "alert.added"
	didChangeAlert         = "alert.changed"
	didRemoveAlert         = "alert.removed"
	didTurnAlertOn         = "alert.turned_on"
	didTurnAlertOff        = "alert.turned_off"
	didAddRecipient        = "recipient.added" // never who. Its changes say if it is by email or SMS
	didTestRecipient       = "recipient.tested"
	didRemoveRecipient     = "recipient.removed"
)

// What a number, key or webhook got, or what is different about it. A new key or webhook has all that
// it can see. One that was changed has only what is different.
const (
	newName      = "name" // which is the detail
	newPhone     = "phone"
	moneyOutOn   = "money_out_on"
	moneyOutOff  = "money_out_off"
	balancesOn   = "balances_on"
	balancesOff  = "balances_off"
	everyNumber  = "every_number"
	someNumbers  = "some_numbers"
	otherNumbers = "other_numbers"
	tillOnly     = "till_only"
	mpesaOnly    = "mpesa_only"
	bothAccounts = "both_accounts"

	theirBusinesses = "businesses" // which are the detail. A role is "role_" and its name
)

// sees says what a new key or webhook gets, beyond money that comes in.
func (a Access) sees() []string {
	out := []string{a.which()}
	if a.Account != "" {
		out = append(out, a.where())
	}
	if a.MoneyOut {
		out = append(out, moneyOutOn)
	}
	if a.Balances {
		out = append(out, balancesOn)
	}
	return out
}

func (a Access) which() string {
	if a.EveryNumber {
		return everyNumber
	}
	return someNumbers
}

func (a Access) where() string {
	switch a.Account {
	case payment.Till:
		return tillOnly
	case payment.MPESA:
		return mpesaOnly
	}
	return bothAccounts
}

// since says what is different from an earlier access. Both have their numbers in order.
func (a Access) since(old Access) (out []string) {
	if a.EveryNumber != old.EveryNumber {
		out = append(out, a.which())
	} else if !a.EveryNumber && !slices.Equal(a.Numbers, old.Numbers) {
		out = append(out, otherNumbers)
	}
	if a.Account != old.Account {
		out = append(out, a.where())
	}
	if a.MoneyOut && !old.MoneyOut {
		out = append(out, moneyOutOn)
	} else if !a.MoneyOut && old.MoneyOut {
		out = append(out, moneyOutOff)
	}
	if a.Balances && !old.Balances {
		out = append(out, balancesOn)
	} else if !a.Balances && old.Balances {
		out = append(out, balancesOff)
	}
	return out
}

// Entry is one line of the activity log.
type Entry struct {
	ID       string
	At       time.Time
	Action   string
	By       Person   // only its ID and name, as it was then. Empty if it was nobody who is signed in
	Business Business // or empty
	Item     string   // the name of what it was done to, as it was then
	Detail   string   // a new name or address, or which browser
	Changes  []string
	Times    int
	Last     time.Time // of those times
}

type byKey struct{}

// By marks everything that is done with the context as done by this person. Without it, a change was
// made by a command on the server.
func By(ctx context.Context, p Person) context.Context { return context.WithValue(ctx, byKey{}, p) }

func by(ctx context.Context) Person {
	p, _ := ctx.Value(byKey{}).(Person)
	return p
}

// note adds an entry. The item is a row of a table that has names, and must be there: note a removal
// before it happens.
func (t tx) note(action string, business BusinessID, table, id, detail string, changes ...string) error {
	var name string
	if err := t.queryRow(`SELECT name FROM `+table+` WHERE id = ?`, id).Scan(&name); err != nil {
		return notFound(err)
	}
	return t.noteNamed(action, business, id, name, detail, changes...)
}

func (t tx) noteNamed(action string, business BusinessID, id, name, detail string, changes ...string) error {
	var person, about *string
	if t.by.ID != "" {
		person = &t.by.ID
	}
	if business != "" {
		about = (*string)(&business)
	}
	// Two within a millisecond would have no order. If the clock was set back, this does not follow it.
	at := now()
	var last sql.NullInt64
	if err := t.queryRow(`SELECT MAX(at) FROM activity WHERE at BETWEEN ? AND ?`, at, at+time.Second.Milliseconds()).Scan(&last); err != nil {
		return err
	}
	if last.Valid {
		at = last.Int64 + 1
	}
	return t.exec(`INSERT INTO activity (id, at, action, person_id, person_name, business_id, item_id, item_name, detail, changes, times, last_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?)`, newID("act"), at, action, person, t.by.Name, about, id, name, clean(detail), strings.Join(changes, " "), at)
}

// noteServer is for what is about the server itself.
func (t tx) noteServer(action, detail string) error {
	return t.noteNamed(action, "", "", "", detail)
}

// WrongPassword notes a failed try to sign in as someone, or to confirm that it is them if they are
// signed in already. p is empty if nobody has the email that was typed. That is noted as well, or
// the time it takes to answer would tell which emails exist. Tries within an hour share one entry,
// so that guessing cannot fill the disk. Those with an unknown email share one a day: programs try
// them on every server, and they must not bury the rest.
func (s *Store) WrongPassword(ctx context.Context, p Person) error {
	return s.write(ctx, func(t tx) error {
		action, since := didFailToSignIn, now()-time.Hour.Milliseconds()
		if p.ID == "" {
			y, m, d := time.Now().In(payment.Nairobi).Date()
			since = time.Date(y, m, d, 0, 0, 0, 0, payment.Nairobi).UnixMilli()
		}
		if t.by.ID != "" {
			action = didFailToConfirm
		}
		return t.failed(action, p, since)
	})
}

// failed counts a try in the entry for the same since then, or makes one.
func (t tx) failed(action string, p Person, since int64) error {
	var id string
	err := t.queryRow(`UPDATE activity SET times = times + 1, last_at = CASE WHEN last_at > ? THEN last_at ELSE ? END WHERE id =
			(SELECT id FROM activity WHERE at >= ? AND action = ? AND item_id = ? ORDER BY at DESC, id DESC LIMIT 1) RETURNING id`,
		now(), now(), since, action, p.ID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return t.noteNamed(action, "", p.ID, p.Name, "")
	}
	return err
}

// Exported and Downloaded come before the file is sent, which must not happen if they fail.
func (s *Store) Exported(ctx context.Context, business BusinessID) error {
	return s.write(ctx, func(t tx) error {
		return t.note(didExport, business, "businesses", string(business), "")
	})
}

func (s *Store) Downloaded(ctx context.Context, backup string) error {
	return s.write(ctx, func(t tx) error { return t.noteNamed(didDownload, "", "", backup, "") })
}

// Activity lists the newest entries, or those older than the one with the id before.
func (s *Store) Activity(ctx context.Context, before string, limit int) ([]Entry, error) {
	query, args := `SELECT a.id, a.at, a.action, COALESCE(a.person_id, ''), a.person_name, COALESCE(a.business_id, ''), COALESCE(b.name, ''),
		a.item_name, a.detail, a.changes, a.times, a.last_at FROM activity a LEFT JOIN businesses b ON b.id = a.business_id`, []any{}
	if before != "" {
		query += ` WHERE (a.at, a.id) < (SELECT at, id FROM activity WHERE id = ?)`
		args = append(args, clean(before))
	}
	return list(ctx, s, func(r scanner) (e Entry, err error) {
		var at, last int64
		var changes string
		err = r.Scan(&e.ID, &at, &e.Action, &e.By.ID, &e.By.Name, &e.Business.ID, &e.Business.Name, &e.Item, &e.Detail, &changes, &e.Times, &last)
		e.At, e.Last, e.Changes = time.UnixMilli(at).UTC(), time.UnixMilli(last).UTC(), strings.Fields(changes)
		return e, err
	}, query+` ORDER BY a.at DESC, a.id DESC LIMIT ?`, append(args, limit)...)
}
