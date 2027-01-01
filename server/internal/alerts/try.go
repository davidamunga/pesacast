package alerts

import (
	"time"

	"github.com/davidamunga/pesacast/server/internal/message"
	"github.com/davidamunga/pesacast/server/internal/payment"
	"github.com/davidamunga/pesacast/server/internal/store"
)

// Tried is what an alert would have done with some payments.
type Tried struct {
	Fits   []store.StoredPayment // the newest first
	SMS    int                   // parts
	Emails int
	Most   int    // SMS on the busiest day
	Over   int    // SMS that its limit would have stopped
	Each   []Cost // one for each action
}

// Cost is about one action.
type Cost struct {
	Text string // for the newest payment that fits, or else for an example
	Low  int    // parts, which are more if a name is longer
	High int
	// Unusual says that the text itself, and not a name, makes it cost more.
	Unusual bool
}

// Try goes over payments that have been. kinds are those of the actions' recipients.
func Try(r store.Alert, kinds []string, business string, all []store.StoredPayment, now time.Time) Tried {
	t := Tried{Each: make([]Cost, len(r.Actions))}
	for i, a := range r.Actions {
		t.Each[i].Unusual = kinds[i] == store.SMS && !message.Usual(message.Straight(a.Text))
	}
	days := map[string]int{}
	add := func(p store.StoredPayment, counts bool) {
		for i, a := range r.Actions {
			text, c := Fill(a.Text, kinds[i], business, p), &t.Each[i]
			n := parts(kinds[i], text)
			if c.High == 0 {
				c.Text, c.Low = text, n
			}
			c.Low, c.High = min(c.Low, n), max(c.High, n)
			switch {
			case !counts:
			case kinds[i] == store.SMS:
				t.SMS += n
				day := p.Time.In(payment.Nairobi).Format(time.DateOnly)
				if days[day]+n > r.SMSLimit {
					t.Over += n
				} else {
					days[day] += n
				}
			default:
				t.Emails++
			}
		}
	}
	for _, p := range all {
		if r.Fits(p) {
			t.Fits = append(t.Fits, p)
		}
	}
	for _, p := range t.Fits {
		add(p, true)
	}
	if len(t.Fits) == 0 {
		example := Example(now)
		add(example, false)
	}
	for _, n := range days {
		t.Most = max(t.Most, n)
	}
	return t
}
