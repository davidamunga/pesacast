package alerts

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/davidamunga/pesacast/server/internal/message"
	"github.com/davidamunga/pesacast/server/internal/store"
)

const (
	// EmailLimit is how many emails may go out in a day before alerts stop sending them. Invites count too.
	EmailLimit = 200

	firstWait  = 30 * time.Second
	longWait   = 10 * time.Minute
	lookAnyway = time.Minute
	afterError = 10 * time.Second // of our own database
	finishIn   = 5 * time.Second
)

// Runner reads the notes that payments leave, and sends what the alerts make of them.
type Runner struct {
	Store *store.Store
	Mail  message.Service
	Log   *slog.Logger
	Now   func() time.Time // time.Now, except in tests
}

// Run goes on until ctx ends, and then lets what is on its way finish. Email and SMS have a queue each,
// so that one provider that is slow does not hold up the other.
func (r *Runner) Run(ctx context.Context) {
	for {
		err := r.Store.GiveUpOnSending(ctx, message.ProblemNoReceipt)
		if err == nil {
			break
		}
		if !r.rest(ctx, err) {
			return
		}
	}
	sending, stop := context.WithCancel(context.WithoutCancel(ctx))
	defer stop()
	var workers sync.WaitGroup
	defer func() {
		late := time.AfterFunc(finishIn, stop)
		workers.Wait()
		late.Stop()
	}()
	var bells []chan struct{}
	for _, kind := range []string{store.Email, store.SMS} {
		bell := make(chan struct{}, 1)
		bells = append(bells, bell)
		workers.Go(func() { r.send(ctx, sending, kind, bell) })
	}
	for {
		if err := r.Match(ctx); err != nil && !r.rest(ctx, err) {
			return
		}
		for _, bell := range bells {
			select {
			case bell <- struct{}{}:
			default:
			}
		}
		if !pause(ctx, r.Store.AlertWork(), lookAnyway) {
			return
		}
	}
}

// pause returns false when the server stops.
func pause(ctx context.Context, bell <-chan struct{}, most time.Duration) bool {
	timer := time.NewTimer(most)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-bell:
	case <-timer.C:
	}
	return true
}

func (r *Runner) rest(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	r.Log.Error("alerts had to wait for the database", "error", err)
	return pause(ctx, nil, afterError)
}

// Match turns every note into the messages that the alerts ask for.
func (r *Runner) Match(ctx context.Context) error {
	for {
		n, err := r.Store.NextNote(ctx)
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		all, err := r.decide(ctx, n)
		if err != nil {
			return err
		}
		if err := r.Store.MakeMessages(ctx, n.Business, n.PaymentID, all, r.Now()); err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
	}
}

func (r *Runner) decide(ctx context.Context, n store.Note) (out []store.Message, err error) {
	p, err := r.Store.Payment(ctx, n.Business, store.FullView(), n.PaymentID)
	if err != nil {
		return nil, err
	}
	b, err := r.Store.Business(ctx, n.Business)
	if err != nil {
		return nil, err
	}
	alerts, err := r.Store.Alerts(ctx, n.Business)
	if err != nil {
		return nil, err
	}
	recipients, err := r.Store.Recipients(ctx, n.Business)
	if err != nil {
		return nil, err
	}
	of := map[string]store.Recipient{}
	for _, v := range recipients {
		of[v.ID] = v
	}
	// A phone with a wrong clock can send a payment from tomorrow.
	ends := n.Arrived
	if p.Time.Before(ends) {
		ends = p.Time
	}
	ends = ends.Add(store.TooLate)
	for _, alert := range alerts {
		if alert.Paused != "" || alert.OnSince.After(n.Arrived) || !alert.Fits(p) {
			continue
		}
		for _, a := range alert.Actions {
			to, ok := of[a.Recipient]
			if !ok {
				continue // removed a moment ago
			}
			text := Fill(a.Text, to.Kind, b.Name, p)
			out = append(out, store.Message{AlertID: alert.ID, Recipient: to, Text: text, Parts: parts(to.Kind, text), Ends: ends})
		}
	}
	return out, nil
}

// send empties one queue again and again.
func (r *Runner) send(ctx, sending context.Context, kind string, bell <-chan struct{}) {
	for {
		if err := r.Empty(ctx, sending, kind); err != nil {
			if !r.rest(ctx, err) {
				return
			}
			continue
		}
		next := lookAnyway
		at, err := r.Store.NextMessageAt(ctx, kind)
		if err == nil {
			next = max(0, min(next, at.Sub(r.Now())))
		} else if !errors.Is(err, store.ErrNotFound) {
			next = afterError
		}
		if !pause(ctx, bell, next) {
			return
		}
	}
}

// Empty sends what is due of one kind. What is on its way goes on with sending after ctx ends.
func (r *Runner) Empty(ctx, sending context.Context, kind string) error {
	for ctx.Err() == nil {
		m, err := r.Store.ClaimMessage(sending, kind, r.Now())
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		start := r.Now()
		got := r.try(sending, m)
		// Also when the server stops: what we know is written down.
		if err := r.Store.SettleMessage(context.WithoutCancel(sending), m, got, r.Now()); err != nil {
			return err
		}
		if got.State == store.Sent {
			r.Log.Info("an alert sent a message", "alert", m.AlertID, "status", got.Status, "ms", r.Now().Sub(start).Milliseconds())
		} else {
			r.Log.Warn("an alert could not send a message", "alert", m.AlertID, "problem", got.Problem, "status", got.Status, "tries", m.Tries+1)
		}
	}
	return nil
}

func (r *Runner) try(ctx context.Context, m store.Message) store.Attempt {
	got, err := Send(ctx, r.Mail, m)
	switch {
	case errors.Is(err, store.ErrLimit):
		return store.Attempt{State: store.Failed, Problem: store.ProblemLimit}
	case errors.Is(err, store.ErrNotFound):
		return store.Attempt{State: store.Failed, Problem: store.ProblemNotSetUp}
	case errors.Is(err, errPaused):
		return store.Attempt{State: store.Failed, Problem: store.ProblemPaused}
	case err != nil && !got.OK && got.Problem == "":
		// Our own database, before anything was sent.
		r.Log.Error("an alert could not read the settings", "error", err)
		got = message.Result{Problem: message.ProblemSettings, Again: true}
	}
	a := store.Attempt{State: store.Failed, Problem: got.Problem, Status: got.Status}
	next := r.Now().Add(min(longWait, firstWait<<min(m.Tries, 10)))
	switch {
	case got.OK:
		a.State = store.Sent
	case got.Problem == message.ProblemNoReceipt:
		a.State = store.Unsure
	case got.Again && next.Before(m.Ends):
		a.State, a.NextAt = store.Waiting, next
	}
	return a
}

var errPaused = errors.New("the provider waits for a test")

// Send hands one message to the provider of its kind, and counts it. The error says that nothing was
// sent, unless there is a result too.
func Send(ctx context.Context, mail message.Service, m store.Message) (message.Result, error) {
	if m.Recipient.Kind == store.Email {
		via, p, err := mail.Email(ctx)
		if err != nil {
			return message.Result{}, err
		}
		if p.Paused != "" {
			return message.Result{}, errPaused
		}
		return mail.SendEmail(ctx, via, EmailLimit, message.Email{To: m.Recipient.Address, Subject: m.AlertName, Text: m.Text})
	}
	via, p, err := mail.SMS(ctx)
	if err != nil {
		return message.Result{}, err
	}
	if p.Paused != "" {
		return message.Result{}, errPaused
	}
	sender := m.Sender
	if sender == "" {
		sender = via.Sender
	}
	return mail.SendSMS(ctx, via, p.Limit, message.SMS{To: m.Recipient.Address, Text: m.Text, Sender: sender})
}

// Paused says whether Send gave up because the provider waits for a test.
func Paused(err error) bool { return errors.Is(err, errPaused) }
