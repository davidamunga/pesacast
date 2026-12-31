package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

type output struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.String()
}

func TestCommands(t *testing.T) {
	for _, c := range []struct {
		args     []string
		code     int
		out, err string
	}{
		{[]string{"version"}, 0, "pesacast-server dev", ""},
		{[]string{"help"}, 0, "PESACAST_LISTEN", ""},
		{[]string{"reset-owner", "--nope"}, 1, "", "nope"},
		{[]string{"reset-owner", "jane"}, 1, "", "--email"},
		{[]string{"setup-link", "x"}, 2, "", "Usage:"},
		{nil, 2, "", "Usage:"},
		{[]string{"srve"}, 2, "", "Usage:"},
		{[]string{"serve", "--port=1"}, 2, "", "Usage:"},
	} {
		var out, errs output
		if got := run(context.Background(), c.args, nil, &out, &errs); got != c.code {
			t.Errorf("%v: code %d, want %d", c.args, got, c.code)
		}
		if !strings.Contains(out.String(), c.out) || !strings.Contains(errs.String(), c.err) {
			t.Errorf("%v: %q %q", c.args, out.String(), errs.String())
		}
	}
}

func TestServesUntilToldToStop(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	var errs output
	done := make(chan int, 1)
	go func() {
		done <- run(ctx, []string{"serve"}, []string{"PESACAST_LISTEN=127.0.0.1:0", "PESACAST_DATA_DIR=" + t.TempDir(), "PESACAST_LISTN=s3cret"}, &output{}, &errs)
	}()
	var addr string
	// Migrations take a while on a busy computer with the race detector on.
	for end := time.Now().Add(30 * time.Second); addr == "" && time.Now().Before(end); {
		if m := regexp.MustCompile(`listen=(\S+)`).FindStringSubmatch(errs.String()); m != nil {
			addr = m[1]
		}
		time.Sleep(10 * time.Millisecond)
	}
	if addr == "" {
		t.Fatal("did not start", errs.String())
	}
	res, err := http.Get("http://" + addr + "/healthz")
	if err != nil {
		t.Fatal(err, errs.String())
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
	stop()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatal(code, errs.String())
		}
	case <-time.After(30 * time.Second):
		t.Fatal("did not stop")
	}
	got := errs.String()
	if !strings.Contains(got, "setting=PESACAST_LISTN") || strings.Contains(got, "s3cret") || !strings.Contains(got, "stopped") {
		t.Fatal(got)
	}
}

func TestSaysWhenThePortIsTaken(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	data := t.TempDir()
	var errs output
	if code := run(context.Background(), []string{"serve"}, []string{"PESACAST_LISTEN=" + ln.Addr().String(), "PESACAST_DATA_DIR=" + data}, &output{}, &errs); code != 1 {
		t.Fatal(code)
	}
	if !strings.Contains(errs.String(), "another program") {
		t.Fatal(errs.String())
	}
	// Work that goes on after the end would write to a database that is closed.
	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(data, "backups")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("it began a backup", err)
	}
}
