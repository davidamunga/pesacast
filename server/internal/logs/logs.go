// Package logs is the only way the server writes logs.
//
// Logs hold ids, sizes and states: never names, amounts, tokens or message bodies (AGENTS.md).
// Three things keep that true. A field is written only if its name is in [Fields]; anything else
// shows as "[hidden]". An error is written as its type unless its text is known to be harmless,
// because database and network errors can repeat the data they failed on. And hygiene_test.go
// refuses log messages that are not fixed text.
package logs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"slices"
	"syscall"
)

const hidden = "[hidden]"

// Fields are the names a log line may use. Before adding one, ask whether its value could ever hold
// something a customer, a phone or an admin typed or received.
var Fields = []string{
	"at",       // where in our code
	"bytes",    // a size
	"database", // sqlite or postgres
	"error",    // see safeError
	"key",      // the id of an API key, never the key
	"listen",   // our own address
	"method",   // one of a fixed list
	"ms",       // a duration
	"new",      // a count
	"number",   // an id
	"person",   // an id
	"problem",  // one of a fixed list, from package payment, deliver, message or store
	"repeated", // a count
	"alert",    // an id
	"route",    // the pattern that matched, not the path
	"sender",   // an id
	"setting",  // the name of a setting, not its value
	"status",
	"tries", // a count
	"version",
	"webhook", // an id
}

func New(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: level, ReplaceAttr: guard}))
}

func guard(groups []string, a slog.Attr) slog.Attr {
	if len(groups) == 0 {
		switch a.Key {
		case slog.TimeKey, slog.LevelKey, slog.MessageKey:
			return a
		}
	}
	if !slices.Contains(Fields, a.Key) {
		return slog.String(a.Key, hidden)
	}
	if err, ok := a.Value.Any().(error); ok {
		return slog.String(a.Key, safeError(err))
	}
	switch a.Value.Kind() {
	case slog.KindAny, slog.KindLogValuer:
		// A struct or slice could carry anything.
		return slog.String(a.Key, hidden)
	}
	return a
}

// These always read the same, whatever failed.
var fixedText = []error{context.Canceled, context.DeadlineExceeded, io.EOF, io.ErrUnexpectedEOF, net.ErrClosed}

func safeError(err error) string {
	for _, known := range fixedText {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno.Error() // "no space left on device", "connection refused"
	}
	// Databases describe an error with the data that caused it. Their codes say enough.
	var postgres interface{ SQLState() string }
	if errors.As(err, &postgres) {
		return "postgres error " + postgres.SQLState()
	}
	var sqlite interface{ Code() int }
	if errors.As(err, &sqlite) {
		return fmt.Sprintf("sqlite error %d", sqlite.Code())
	}
	return fmt.Sprintf("%T", err)
}

// ForHTTP is for http.Server.ErrorLog. Go's messages there include visitors' addresses and
// whatever they sent, so only the fact and the size are kept.
func ForHTTP(l *slog.Logger) *log.Logger { return log.New(httpWriter{l}, "", 0) }

type httpWriter struct{ l *slog.Logger }

func (w httpWriter) Write(b []byte) (int, error) {
	w.l.Warn("a connection had a problem", "bytes", len(b))
	return len(b), nil
}
