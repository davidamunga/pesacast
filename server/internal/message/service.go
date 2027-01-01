package message

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/davidamunga/pesacast/server/internal/store"
)

// The adapters, as the settings name them. One for a single provider gets a name here too, and a case
// in Service.Email or Service.SMS.
const (
	AdapterSMTP = "smtp"
	AdapterHTTP = "http"
)

// Service sends through the providers that the owner set up, and counts what goes out.
type Service struct {
	Store        *store.Store
	AllowPrivate bool
	Now          func() time.Time
}

// SMSSettings are what is kept for AdapterHTTP.
type SMSSettings struct {
	HTTP
	Sender string `json:"sender,omitempty"` // for a business without a name of its own
	Typed  string `json:"typed"`            // the body as the owner wrote it, with its lines
}

// Email gives the settings, also while they are paused. store.ErrNotFound says that there are none.
func (s Service) Email(ctx context.Context) (SMTP, store.Provider, error) {
	var out SMTP
	p, err := s.load(ctx, store.Email, AdapterSMTP, &out)
	out.AllowPrivate = s.AllowPrivate
	return out, p, err
}

// SMS is like Email.
func (s Service) SMS(ctx context.Context) (SMSSettings, store.Provider, error) {
	var out SMSSettings
	p, err := s.load(ctx, store.SMS, AdapterHTTP, &out)
	out.AllowPrivate = s.AllowPrivate
	return out, p, err
}

func (s Service) load(ctx context.Context, kind, adapter string, into any) (store.Provider, error) {
	p, err := s.Store.Provider(ctx, kind, s.Now())
	if err != nil {
		return p, err
	}
	if p.Adapter != adapter {
		return p, fmt.Errorf("this version has no adapter for the %s settings", kind)
	}
	return p, json.Unmarshal(p.Settings, into)
}

// SendEmail tries once, and counts the message. It gives store.ErrLimit if as many as the limit went out
// today. A limit of 0 is none.
func (s Service) SendEmail(ctx context.Context, via EmailSender, limit int, e Email) (Result, error) {
	return s.counted(ctx, store.Email, 1, limit, func() Result { return via.SendEmail(ctx, e) })
}

// SendSMS is like SendEmail. A long message counts as several, as the provider charges it.
func (s Service) SendSMS(ctx context.Context, via SMSSender, limit int, m SMS) (Result, error) {
	return s.counted(ctx, store.SMS, Parts(m.Text), limit, func() Result { return via.SendSMS(ctx, m) })
}

func (s Service) counted(ctx context.Context, kind string, parts, limit int, send func() Result) (Result, error) {
	at := s.Now()
	if err := s.Store.CountMessage(ctx, kind, parts, limit, at); err != nil {
		return Result{}, err
	}
	r := send()
	if !r.OK && r.Problem != ProblemNoReceipt {
		// Whoever asked may be gone. It still did not go out.
		if err := s.Store.UncountMessage(context.WithoutCancel(ctx), kind, parts, at); err != nil {
			return r, err
		}
	}
	return r, nil
}
