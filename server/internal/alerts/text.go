// Package alerts sends the emails and SMS that an owner's alerts ask for. See ADR-0050.
package alerts

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/davidamunga/pesacast/server/internal/message"
	"github.com/davidamunga/pesacast/server/internal/payment"
	"github.com/davidamunga/pesacast/server/internal/store"
)

var blank = regexp.MustCompile(`\[[^\[\]]*\]`)

const longest = 80 // letters of a name in a message

// filled gives what goes in a blank, or false for one that we do not know.
func filled(name, business string, p store.StoredPayment) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "amount":
		return Amount(p.Amount), true
	case "name":
		return cmp.Or(oneLine(p.Party), "no name"), true
	case "code":
		return oneLine(p.Ref), true
	case "time":
		return p.Time.In(payment.Nairobi).Format("15:04"), true
	case "your number":
		return oneLine(p.NumberName), true
	case "business":
		return oneLine(business), true
	}
	return "", false
}

// oneLine is for what other people wrote: it must not look like a part of the message.
func oneLine(s string) string {
	s = strings.Join(strings.FieldsFunc(s, func(c rune) bool { return unicode.IsSpace(c) || unicode.IsControl(c) }), " ")
	if r := []rune(s); len(r) > longest {
		return string(r[:longest])
	}
	return s
}

// Amount writes cents as 12,500.00.
func Amount(cents int64) string {
	whole, rest := strconv.FormatInt(cents/100, 10), strconv.FormatInt(cents%100+100, 10)[1:]
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	return whole + "." + rest
}

// Unknown is the first blank in a text that cannot be filled in, or empty.
func Unknown(text string) string {
	for _, b := range blank.FindAllString(text, -1) {
		if _, ok := filled(b[1:len(b)-1], "", store.StoredPayment{}); !ok {
			return b
		}
	}
	return ""
}

// Fill puts a payment into a text. It goes over the text once, so a name with brackets stays as it is.
func Fill(text, kind, business string, p store.StoredPayment) string {
	out := blank.ReplaceAllStringFunc(text, func(b string) string {
		if with, ok := filled(b[1:len(b)-1], business, p); ok {
			return with
		}
		return b
	})
	if kind == store.SMS {
		return message.Straight(out)
	}
	return out
}

func parts(kind, text string) int {
	if kind == store.SMS {
		return message.Parts(text)
	}
	return 1
}

// Example is for a test. It is no real payment, and nobody should take it for one.
func Example(now time.Time) store.StoredPayment {
	return store.StoredPayment{NumberName: "Your number", Payment: store.Payment{
		Ref: "TEST000000", Time: now, Direction: payment.Received, Account: payment.MPESA, Currency: "KES", Amount: 100_000, Party: "Test Person"}}
}
