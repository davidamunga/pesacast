package payment

import (
	"encoding/json"
	"fmt"
	"time"
)

// Transaction is how a payment is written for other people's systems: in webhooks and in the public
// API. It has the names and units of docs/webhook-payload.schema.json, so amounts are in shillings.
type Transaction struct {
	Type      string       `json:"type"`
	Direction string       `json:"direction"`
	Account   string       `json:"account"`
	Amount    json.Number  `json:"amount"`
	Currency  string       `json:"currency"`
	From      string       `json:"from"`
	Ref       string       `json:"ref"`
	Time      string       `json:"time"`
	Balance   *json.Number `json:"balance,omitempty"`
	Cost      *json.Number `json:"transaction_cost,omitempty"`
}

func (p Payment) Transaction() Transaction {
	t := Transaction{Type: p.Type, Direction: p.Direction, Account: p.Account, Amount: Shillings(p.Amount), Currency: p.Currency, From: p.Party, Ref: p.Ref, Time: Stamp(p.Time)}
	if p.Balance != nil {
		n := Shillings(*p.Balance)
		t.Balance = &n
	}
	if p.Cost != nil {
		n := Shillings(*p.Cost)
		t.Cost = &n
	}
	return t
}

// Stamp writes a time as M-PESA means it, in Kenya. It is part of a payment's identity, so the same
// moment must always give the same text.
func Stamp(t time.Time) string { return t.In(Nairobi).Format("2006-01-02T15:04:05.999Z07:00") }

// Shillings writes whole cents as a JSON number without rounding.
func Shillings(cents int64) json.Number {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	return json.Number(fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100))
}
