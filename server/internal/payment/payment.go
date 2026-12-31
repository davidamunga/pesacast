// Package payment reads what the phone and desktop apps send (docs/webhook-payload.schema.json).
//
// It is forgiving on purpose. The sender deletes its copy of whatever we refuse, so anything that
// is not clearly broken is accepted, and what cannot be read in full is reported as a problem for
// someone to look at.
package payment

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"
	"unicode"
)

// Payment uses whole cents. Balance and Cost are nil when the message did not say.
type Payment struct {
	Ref       string
	Time      time.Time
	Direction string // received, or one of the many that are not a payment to the owner. New ones come
	Account   string // MPESA, Till, or one we do not know yet
	Type      string
	Currency  string
	Amount    int64
	Party     string
	Balance   *int64
	Cost      *int64
}

// The accounts that a payment can be about (ADR-0036).
const (
	MPESA = "mpesa"
	Till  = "till"
)

// Received is the only direction that is money from someone else.
const Received = "received"

// Moved says whether it is the owner's own money that went from one place to another, or came back.
// It is neither income nor spending.
func Moved(direction string) bool {
	switch direction {
	case "deposited", "reversed", "settlement_in", "settlement_out":
		return true
	}
	return false
}

// Message is one request.
type Message struct {
	Test     bool // from the app's test button; it holds no payment
	Payments []Payment
	Source   string   // android or desktop, or empty if it did not say
	Device   string   // the app's own id for itself, or empty
	Problem  string   // why some of it could not be read, if so. Never repeats what was sent
	CheckIn  *CheckIn // what the phone said about itself, if this is a check-in
}

// CheckIn is what a phone says about itself, every 15 minutes (ADR-0045).
type CheckIn struct {
	Battery  *int // percent, or nil if it did not say
	Charging bool
	Reads    bool // it may read messages
	Waiting  int  // payments that it could not send yet
	Version  string
}

// ErrUnreadable is for what no version of this server could ever read.
var ErrUnreadable = errors.New("not a JSON object")

const (
	supportedVersion = "1"
	maxCents         = 1e15 // far above any payment, and still exact
	// Longer ones would not fit in the database's index, and would fail again on every retry.
	maxRef       = 64
	maxDirection = 32
	maxDevice    = 64
	maxVersion   = 32
	maxWaiting   = 1e6
)

// The phone's test button sends this to a desktop, and desktops up to 0.10 pass it on like a payment.
const (
	testRef   = "TEST001XYZ"
	testParty = "Test Sender"
)

func Read(body []byte) (Message, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil || top == nil {
		return Message{}, ErrUnreadable
	}
	if string(top["test"]) == "true" {
		return Message{Test: true, CheckIn: readCheckIn(top["phone"])}, nil
	}
	if string(top["schema_version"]) != supportedVersion {
		return Message{Problem: "sent in a format this version does not know"}, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(top["transactions"], &items); err != nil || len(items) == 0 {
		return Message{Problem: "it holds no payments"}, nil
	}
	var m Message
	var device string
	if json.Unmarshal(top["device_id"], &device) == nil && plain(device, maxDevice) {
		m.Device = device
	}
	if source := strings.Trim(string(top["source"]), `"`); source == "android" || source == "desktop" {
		m.Source = source
	}
	tests := 0
	for _, item := range items {
		p, problem := readOne(item)
		if problem == "" && p.Ref == testRef && p.Party == testParty {
			tests++
		} else if problem == "" {
			m.Payments = append(m.Payments, p)
		} else if m.Problem == "" {
			m.Problem = problem
		}
	}
	m.Test = tests == len(items)
	return m, nil
}

// readCheckIn returns nil for a plain test. What a phone got wrong is left out: that it is on is what
// matters.
func readCheckIn(phone json.RawMessage) *CheckIn {
	var is map[string]json.RawMessage
	if json.Unmarshal(phone, &is) != nil || is == nil {
		return nil
	}
	c := CheckIn{Charging: string(is["charging"]) == "true", Reads: string(is["reads_messages"]) != "false"}
	var n int
	if json.Unmarshal(is["battery"], &n) == nil && string(is["battery"]) != "null" && n >= 0 && n <= 100 {
		c.Battery = &n
	}
	var waiting int
	if json.Unmarshal(is["waiting"], &waiting) == nil && waiting > 0 && waiting <= maxWaiting {
		c.Waiting = waiting
	}
	var version string
	if json.Unmarshal(is["app_version"], &version) == nil && plain(version, maxVersion) {
		c.Version = version
	}
	return &c
}

func readOne(item json.RawMessage) (Payment, string) {
	var t struct {
		Type      string
		Direction string
		Account   string
		Amount    *float64
		Currency  string
		From      string
		Ref       string
		Time      string
		Balance   *float64
		Cost      *float64 `json:"transaction_cost"`
	}
	if err := json.Unmarshal(item, &t); err != nil || bytes.Equal(item, []byte("null")) {
		return Payment{}, "a payment is not in the expected form"
	}
	p := Payment{
		Ref:       strings.TrimSpace(t.Ref),
		Direction: strings.TrimSpace(t.Direction),
		Account:   strings.TrimSpace(t.Account),
		Type:      t.Type,
		Currency:  t.Currency,
		Party:     strings.TrimSpace(t.From),
	}
	if p.Type == "" {
		p.Type = "mpesa_txn"
	}
	if p.Currency == "" {
		p.Currency = "KES"
	}
	if !plain(p.Account, maxDirection) {
		p.Account = MPESA // apps before 0.13 do not say
	}
	if !plain(p.Ref, maxRef) {
		return Payment{}, "a payment has no usable code"
	}
	if !plain(p.Direction, maxDirection) {
		return Payment{}, "a payment does not say if money came in or went out"
	}
	var ok bool
	if p.Time, ok = readTime(t.Time); !ok {
		return Payment{}, "a payment has no usable time"
	}
	amount, ok := cents(t.Amount)
	if !ok || amount == nil || *amount < 0 {
		return Payment{}, "a payment has no usable amount"
	}
	p.Amount = *amount
	// These are extra. An odd one is no reason to set the payment aside.
	p.Balance, _ = cents(t.Balance)
	p.Cost, _ = cents(t.Cost)
	return p, ""
}

func plain(s string, limit int) bool {
	return s != "" && len(s) <= limit && !strings.ContainsFunc(s, unicode.IsControl)
}

// cents rounds, because 0.29 as a binary number times 100 is a little under 29.
func cents(amount *float64) (*int64, bool) {
	if amount == nil {
		return nil, true
	}
	c := math.Round(*amount * 100)
	if math.Abs(c) > maxCents {
		return nil, false
	}
	n := int64(c)
	return &n, true
}

// Nairobi is the time that M-PESA writes, and that a day is counted in. It has no daylight saving.
var Nairobi = time.FixedZone("EAT", 3*60*60)

// readTime takes every form Android's and the desktop's libraries write. Whole milliseconds are kept.
func readTime(s string) (time.Time, bool) {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "[") // 2026-12-29T10:00+03:00[Africa/Nairobi]
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04Z07:00", "2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(layout, s, Nairobi); err == nil {
			return t.UTC().Truncate(time.Millisecond), true
		}
	}
	return time.Time{}, false
}
