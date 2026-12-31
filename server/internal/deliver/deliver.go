// Package deliver sends payments to people's own systems. See ADR-0023.
//
// The queue is in the database, and each webhook has one: payments go out in order, one at a time,
// and one slow system never holds up another. Everything can arrive twice, never not at all.
package deliver

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/davidamunga/pesacast/server/internal/payment"
	"github.com/davidamunga/pesacast/server/internal/secret"
	"github.com/davidamunga/pesacast/server/internal/store"
)

const (
	tryWithin  = 10 * time.Second
	firstWait  = 5 * time.Second
	longWait   = 15 * time.Minute
	giveUp     = 24 * time.Hour
	fewest     = 20 // tries before giving up, for a computer that slept through the 24 hours
	atOnce     = 16 // webhooks
	lookAnyway = time.Minute
	afterError = 10 * time.Second // of our own database
	finishIn   = 5 * time.Second
)

// Why a try failed. The admin has words for each.
const (
	ProblemAnswer      = "answer" // see the status
	ProblemTimeout     = "timeout"
	ProblemName        = "name" // it does not exist
	ProblemCertificate = "certificate"
	ProblemNotAllowed  = "not_allowed" // a private address
	ProblemUnreachable = "unreachable"
)

type Sender struct {
	Store   *store.Store
	Log     *slog.Logger
	Version string
	// AllowPrivate is for systems on the same computer or network.
	AllowPrivate bool
	Now          func() time.Time // time.Now, except in tests

	once        sync.Once
	safe, plain *http.Client
}

// Result is how one request went.
type Result struct {
	OK      bool
	Status  int    // 0 if there was no answer
	Problem string // empty if OK
}

type named struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Phone string `json:"phone,omitempty"`
}

// Item is a payment as other people's systems see it, in webhooks and in the public API.
type Item struct {
	payment.Transaction
	ID     string `json:"id"`
	Seq    int64  `json:"seq"`
	Number named  `json:"number"`
}

func NewItem(p store.StoredPayment) Item {
	return Item{p.Transaction(), p.ID, p.Seq, named{p.NumberID, p.NumberName, p.NumberPhone}}
}

// envelope is what the phone sends too (docs/webhook-payload.schema.json).
type envelope struct {
	SchemaVersion int    `json:"schema_version"`
	Source        string `json:"source"`
	DeviceID      string `json:"device_id"`
	ExportedAt    string `json:"exported_at"`
	Test          bool   `json:"test,omitempty"`
	Transactions  []Item `json:"transactions"`
	Count         int    `json:"count"`
	Business      named  `json:"business"`
}

func (s *Sender) seal(t store.Target, source, device string, items ...Item) envelope {
	return envelope{1, source, device, s.Now().UTC().Format("2006-01-02T15:04:05.000Z"), len(items) == 0, append([]Item{}, items...), len(items),
		named{ID: string(t.Business.ID), Name: t.Business.Name}}
}

// Test asks a system whether it would take payments. Nothing is stored about it.
func (s *Sender) Test(ctx context.Context, t store.Target) Result {
	return s.post(ctx, t, s.seal(t, "android", t.ID), "test-"+rand.Text())
}

func (s *Sender) send(ctx context.Context, t store.Target, o store.Outgoing) Result {
	if !t.Balances {
		o.Balance = nil
	}
	i := NewItem(o.StoredPayment)
	// The phone's key has no direction. Here it is needed: a transfer between two of a business's own
	// numbers has the same code and time on both sides.
	return s.post(ctx, t, s.seal(t, o.Source, o.Device, i), i.Ref+"@"+i.Time+"@"+i.Direction)
}

func (s *Sender) post(ctx context.Context, t store.Target, what envelope, key string) Result {
	s.once.Do(func() { s.safe, s.plain = Client(s.AllowPrivate, false), Client(s.AllowPrivate, true) })
	body, err := json.Marshal(what)
	if err != nil || CheckURL(t.URL, s.AllowPrivate) != nil {
		return Result{Problem: ProblemNotAllowed}
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, t.URL, bytes.NewReader(body))
	if err != nil {
		return Result{Problem: ProblemNotAllowed}
	}
	timestamp := strconv.FormatInt(s.Now().Unix(), 10)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("User-Agent", "PesaCast-Server/"+s.Version)
	r.Header.Set("Idempotency-Key", key)
	r.Header.Set("X-PesaCast-Device-Id", what.DeviceID)
	r.Header.Set("X-PesaCast-Timestamp", timestamp)
	r.Header.Set("X-PesaCast-Signature", secret.Sign(t.Secret, timestamp, body))
	client := s.safe
	if r.URL.Scheme == "http" {
		client = s.plain
	}
	res, err := client.Do(r)
	if err != nil {
		return Result{Problem: Why(err)}
	}
	defer res.Body.Close()
	io.CopyN(io.Discard, res.Body, 64<<10) // so that the connection can be used again
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return Result{OK: true, Status: res.StatusCode}
	}
	return Result{Status: res.StatusCode, Problem: ProblemAnswer}
}

// Why says in one word what went wrong with a connection.
func Why(err error) string {
	var timeout interface{ Timeout() bool }
	var name *net.DNSError
	var certificate *tls.CertificateVerificationError
	switch {
	case errors.Is(err, errNotAllowed):
		return ProblemNotAllowed
	case errors.As(err, &certificate):
		return ProblemCertificate
	case errors.As(err, &name) && name.IsNotFound:
		return ProblemName
	case errors.As(err, &timeout) && timeout.Timeout():
		return ProblemTimeout
	}
	return ProblemUnreachable
}

// judge decides what a try means for the payment and for the webhook.
func judge(r Result, w store.Webhook, now time.Time) store.Outcome {
	o := store.Outcome{At: now, State: store.Delivered, Status: r.Status, Problem: r.Problem}
	switch {
	case r.OK:
		return o
	case r.Status == http.StatusUnauthorized, r.Status == http.StatusForbidden:
		// The secret is wrong. More tries cannot help, and every payment would be refused.
		o.State, o.Pause, o.NextAt = store.Waiting, store.PausedRefused, now
		return o
	case r.Status >= 400 && r.Status < 500 && !mayPass(r.Status):
		o.State = store.Failed // it is about this payment, so the next one can go
		return o
	}
	o.State = store.Waiting
	o.NextAt = now.Add(wait(w.Tries))
	if w.Tries+1 >= fewest && !w.FailingSince.IsZero() && now.Sub(w.FailingSince) >= giveUp {
		o.Pause = store.PausedGaveUp
	}
	return o
}

// mayPass is for refusals that are about the address or the moment, not about the payment. A tunnel
// that is off, for example, answers 404.
func mayPass(status int) bool {
	switch status {
	case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusRequestTimeout, http.StatusGone, http.StatusTooEarly, http.StatusTooManyRequests:
		return true
	}
	return false
}

// wait doubles from 5 seconds to 15 minutes.
func wait(tries int) time.Duration { return min(longWait, firstWait<<min(tries, 10)) }

// Run delivers until ctx ends, and then lets what is on its way finish.
func (s *Sender) Run(ctx context.Context) {
	sending, stop := context.WithCancel(context.WithoutCancel(ctx))
	defer stop()
	var workers sync.WaitGroup
	defer func() {
		late := time.AfterFunc(finishIn, stop)
		workers.Wait()
		late.Stop()
	}()

	busy := map[string]bool{}
	done := make(chan string)
	for {
		next := lookAnyway
		due, err := s.Store.DueWebhooks(ctx)
		if err != nil && ctx.Err() == nil {
			s.Log.Error("could not look for payments to deliver", "error", err)
			next = afterError
		}
		for _, d := range due {
			if busy[d.ID] {
				continue // it looks for more by itself
			}
			if left := d.At.Sub(s.Now()); left > 0 {
				next = min(next, left)
				break // the rest are later
			}
			if len(busy) == atOnce {
				break
			}
			busy[d.ID] = true
			workers.Go(func() {
				s.empty(ctx, sending, d)
				select {
				case done <- d.ID:
				case <-ctx.Done():
				}
			})
		}
		timer := time.NewTimer(next)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case id := <-done:
			delete(busy, id)
		case <-s.Store.Outbox():
		case <-timer.C:
		}
		timer.Stop()
	}
}

// empty sends one webhook's payments until none is left, one fails, or the server stops.
func (s *Sender) empty(ctx, sending context.Context, d store.Due) {
	for ctx.Err() == nil {
		// Read again each time: it may have been paused or changed.
		t, err := s.Store.Target(ctx, d.Business, d.ID)
		if errors.Is(err, store.ErrNotFound) || err == nil && t.Paused != "" {
			return
		}
		var o store.Outgoing
		if err == nil {
			o, err = s.Store.NextOutgoing(ctx, d.Business, d.ID)
			if errors.Is(err, store.ErrNotFound) {
				return
			}
		}
		if err != nil {
			s.rest(ctx, d, err)
			return
		}
		start := s.Now()
		r := s.send(sending, t, o)
		if sending.Err() != nil {
			return // the server stops. We do not know how it went, so it goes again next time
		}
		outcome := judge(r, t.Webhook, s.Now())
		if err := s.Store.Settle(sending, d.Business, t.Webhook, o.ID, outcome); err != nil {
			s.rest(ctx, d, err)
			return
		}
		switch {
		case outcome.State == store.Delivered:
			s.Log.Info("delivered", "webhook", d.ID, "status", r.Status, "ms", s.Now().Sub(start).Milliseconds())
		case outcome.State == store.Failed:
			s.Log.Warn("a payment was refused for good", "webhook", d.ID, "status", r.Status)
		case outcome.Pause != "":
			s.Log.Warn("a webhook was paused", "webhook", d.ID, "status", r.Status, "problem", r.Problem, "tries", t.Tries+1)
			return
		default:
			s.Log.Warn("could not deliver, will try again", "webhook", d.ID, "status", r.Status, "problem", r.Problem, "tries", t.Tries+1)
			return
		}
	}
}

// rest keeps a broken database from being asked in a tight loop.
func (s *Sender) rest(ctx context.Context, d store.Due, err error) {
	if ctx.Err() != nil {
		return
	}
	s.Log.Error("could not deliver because of the database", "webhook", d.ID, "error", err)
	select {
	case <-ctx.Done():
	case <-time.After(afterError):
	}
}
