package logs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"testing"
)

func line(f func(*slog.Logger)) string {
	var b bytes.Buffer
	f(New(&b, slog.LevelInfo))
	return b.String()
}

func TestFieldsNotOnTheListAreHidden(t *testing.T) {
	got := line(func(l *slog.Logger) {
		l.Info("x", "token", "s3cret", "status", 200)
		l.With("name", "s3cret").Info("x")
		l.WithGroup("g").Info("x", "msg", "s3cret", "time", "s3cret")
		l.Info("x", slog.Group("status", "amount", "s3cret"))
	})
	if strings.Contains(got, "s3cret") || !strings.Contains(got, "status=200") || !strings.Contains(got, "token=[hidden]") {
		t.Fatal(got)
	}
}

func TestValuesThatCouldCarryAnythingAreHidden(t *testing.T) {
	got := line(func(l *slog.Logger) {
		l.Info("x", "status", struct{ Body string }{"s3cret"}, "bytes", []byte("s3cret"), "at", valuer{})
	})
	if strings.Contains(got, "s3cret") {
		t.Fatal(got)
	}
}

type valuer struct{}

func (valuer) LogValue() slog.Value { return slog.AnyValue([]string{"s3cret"}) }

func TestErrorsDoNotRepeatData(t *testing.T) {
	_, noFile := os.Open("/s3cret/missing")
	for _, c := range []struct {
		err  error
		want string
	}{
		{errors.New("duplicate key s3cret"), "*errors.errorString"},
		{&url.Error{Op: "Post", URL: "https://user:s3cret@host", Err: errors.New("s3cret")}, "*url.Error"},
		{fmt.Errorf("s3cret: %w", context.DeadlineExceeded), "context deadline exceeded"},
		{noFile, "no such file or directory"},
		{fmt.Errorf("x: %w", pgError{errors.New("s3cret")}), "postgres error 23505"},
		{fmt.Errorf("x: %w", liteError{errors.New("s3cret")}), "sqlite error 13"},
	} {
		got := line(func(l *slog.Logger) { l.Error("x", "error", c.err) })
		if strings.Contains(got, "s3cret") || !strings.Contains(got, c.want) {
			t.Errorf("want %q in %s", c.want, got)
		}
	}
}

type pgError struct{ error }

func (pgError) SQLState() string { return "23505" }

type liteError struct{ error }

func (liteError) Code() int { return 13 }

func TestGoHTTPMessagesKeepOnlyTheirSize(t *testing.T) {
	got := line(func(l *slog.Logger) { ForHTTP(l).Print("http: panic serving 10.0.0.1: s3cret") })
	if strings.Contains(got, "s3cret") || strings.Contains(got, "10.0.0.1") || !strings.Contains(got, "bytes=") {
		t.Fatal(got)
	}
}
