// Package ingest receives payments at POST /in/{number}.
//
// The answer decides what happens to the sender's only copy. The phone app keeps a payment and tries
// again after 408, 429 or 5xx, keeps it and stops until someone looks after 401 or 403, and deletes
// it after everything else (docs/protocol.md). So 400 and 413 are only for what can never be stored,
// and nothing here redirects or answers 404.
package ingest

import (
	"crypto/hmac"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/davidamunga/pesacast/server/internal/payment"
	"github.com/davidamunga/pesacast/server/internal/secret"
	"github.com/davidamunga/pesacast/server/internal/store"
)

const (
	maxBody  = 1 << 20 // a phone sends a few hundred bytes; this fits thousands from a desktop
	maxSkew  = 5 * time.Minute
	bodyTime = 30 * time.Second
)

// The app shows the first line of an answer to its user, up to 100 characters.
const (
	sayAddress   = "This is not a PesaCast address. Copy it again from your server."
	sayUnknown   = "This device is not connected. Check the address, token and secret."
	saySecret    = "The signing secret is wrong. Copy it again from your server."
	sayMustSign  = "This device used to sign its messages. Add its signing secret again."
	sayClock     = "This phone's clock is wrong. Turn on automatic date and time."
	sayBroken    = "The message could not be read."
	sayTooBig    = "Too many payments at once. Send fewer."
	sayCutOff    = "The message did not arrive in full."
	sayNotStored = "The server could not save this. It will be sent again."
)

// checkIn asks a phone to say that it is on, every 15 minutes (ADR-0045). The phone looks for it on each
// answer that accepts something, and stops when it is no longer there.
const checkIn = "X-PesaCast-Check-In"

type Handler struct {
	Store *store.Store
	Log   *slog.Logger
	Now   func() time.Time // time.Now, except in tests
}

// ServeHTTP answers for every path that starts with /in.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	number, ok := strings.CutPrefix(r.URL.Path, "/in/")
	if !ok || number == "" || strings.Contains(number, "/") || r.Method != http.MethodPost {
		say(w, http.StatusUnauthorized, sayAddress)
		return
	}
	// Looked up before reading the body, so strangers cannot make us hold large ones.
	known, err := h.Store.Credentials(r.Context(), number)
	if err != nil {
		h.Log.Error("could not look up a sender", "error", err)
		say(w, http.StatusServiceUnavailable, sayNotStored)
		return
	}
	if len(known) == 0 {
		say(w, http.StatusUnauthorized, sayUnknown)
		return
	}
	http.NewResponseController(w).SetReadDeadline(time.Now().Add(bodyTime))
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		if tooBig := (*http.MaxBytesError)(nil); errors.As(err, &tooBig) {
			say(w, http.StatusRequestEntityTooLarge, sayTooBig)
			return
		}
		say(w, http.StatusRequestTimeout, sayCutOff)
		return
	}

	now := h.Now()
	sender, signed, why := check(known, r.Header, body, now)
	if why != "" {
		say(w, http.StatusUnauthorized, why)
		return
	}
	message, err := payment.Read(body)
	if err != nil {
		h.Log.Warn("a message could not be read", "sender", sender.SenderID, "bytes", len(body))
		say(w, http.StatusBadRequest, sayBroken)
		return
	}
	if message.Test {
		// This writes too, so a test that passes means that payments can be saved.
		if c := message.CheckIn; c != nil {
			err = h.Store.CheckIn(r.Context(), sender.Business, sender.SenderID, now, signed,
				store.PhoneState{Battery: c.Battery, Charging: c.Charging, Reads: c.Reads, Unsent: c.Waiting, Version: c.Version})
		} else {
			err = h.Store.Heard(r.Context(), sender.Business, sender.SenderID, now, signed)
		}
		if err != nil {
			h.notStored(w, sender, err)
			return
		}
		w.Header().Set(checkIn, "yes")
		w.WriteHeader(http.StatusNoContent)
		return
	}

	saved, err := h.Store.Record(r.Context(), sender.Business, store.Event{
		SenderID: sender.SenderID, Source: message.Source, Device: message.Device, At: now, Body: body, Signed: signed, Problem: message.Problem, Payments: message.Payments,
	})
	if err != nil {
		h.notStored(w, sender, err)
		return
	}
	fresh := 0
	for _, s := range saved {
		if s.New {
			fresh++
		}
	}
	h.Log.Info("received", "sender", sender.SenderID, "bytes", len(body), "new", fresh, "repeated", len(saved)-fresh)
	if message.Problem != "" {
		h.Log.Warn("part of a message was set aside", "sender", sender.SenderID, "problem", message.Problem)
	}
	w.Header().Set(checkIn, "yes")
	say(w, http.StatusOK, "Saved.")
}

func (h *Handler) notStored(w http.ResponseWriter, sender store.Credential, err error) {
	if errors.Is(err, store.ErrNotFound) {
		say(w, http.StatusUnauthorized, sayUnknown) // disconnected a moment ago
		return
	}
	h.Log.Error("could not save a message", "sender", sender.SenderID, "error", err)
	say(w, http.StatusServiceUnavailable, sayNotStored)
}

// check finds who sent a request. A signature is enough by itself. A token is enough only for a
// sender that has never signed: the desktop app cannot, and a phone's token alone may have leaked.
// If the request is refused, why says what to tell the sender.
func check(known []store.Credential, header http.Header, body []byte, now time.Time) (sender store.Credential, signed bool, why string) {
	byToken := -1
	if scheme, token, _ := strings.Cut(header.Get("Authorization"), " "); strings.EqualFold(scheme, "Bearer") {
		for i, c := range known {
			if c.HasToken(strings.TrimSpace(token)) {
				byToken = i
			}
		}
	}
	signature := header.Get("X-PesaCast-Signature")
	if signature == "" {
		switch {
		case byToken < 0:
			return sender, false, sayUnknown
		case known[byToken].MustSign:
			return sender, false, sayMustSign
		}
		return known[byToken], false, ""
	}

	timestamp := header.Get("X-PesaCast-Timestamp")
	for _, c := range known {
		if !hmac.Equal([]byte(signature), []byte(secret.Sign(c.Secret, timestamp, body))) {
			continue
		}
		// An old message with a good signature may be a copy that someone kept.
		seconds, err := strconv.ParseInt(timestamp, 10, 64)
		if err != nil || now.Sub(time.Unix(seconds, 0)).Abs() > maxSkew {
			return sender, false, sayClock
		}
		return c, true, ""
	}
	if byToken >= 0 {
		return sender, false, saySecret
	}
	return sender, false, sayUnknown
}

func say(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	io.WriteString(w, text+"\n")
}
