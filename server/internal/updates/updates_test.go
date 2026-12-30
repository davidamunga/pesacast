package updates

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/davidamunga/pesacast/server/internal/logs"
)

func github(t *testing.T, status *atomic.Int32, body string) (address string, asked *atomic.Int32) {
	asked = new(atomic.Int32)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.Header.Get("User-Agent") != "pesacast-server" || r.Header.Get("Cookie") != "" || r.ContentLength > 0 {
			t.Error("it says more than it has to", r.Header)
		}
		w.WriteHeader(int(status.Load()))
		io.WriteString(w, body)
	}))
	t.Cleanup(s.Close)
	return s.URL, asked
}

func TestLook(t *testing.T) {
	const all = `[{"tag_name":"pesacast@9.9.9"},{"tag_name":"pesacast-server@0.9.1"},{"tag_name":"pesacast-server@0.10.0"},
		{"tag_name":"pesacast-server@0.11.0","draft":true},{"tag_name":"pesacast-server@0.12.0","prerelease":true},
		{"tag_name":"pesacast-server@<b>1.0.0"},{"tag_name":"pesacast-server@0.2.0"}]`
	var status atomic.Int32
	status.Store(200)
	from, asked := github(t, &status, all)
	for ours, newer := range map[string]bool{"0.9.1": true, "0.10.0": false, "0.10.1": false, "dev": false} {
		now := time.Now()
		c := &Checker{Version: ours, Log: logs.New(io.Discard, slog.LevelInfo), Now: func() time.Time { return now }, From: from}
		if f := c.Found(); f != (Found{}) {
			t.Fatal(f)
		}
		if f := c.Look(t.Context()); f != (Found{Latest: "0.10.0", Newer: newer, At: now}) {
			t.Fatal(ours, f)
		}
		before := asked.Load()
		c.Look(t.Context())
		if asked.Load() != before {
			t.Fatal("it asked again at once")
		}
		// What it knew stays when GitHub does not answer, and somebody who left counts for nothing.
		now = now.Add(notAgainFor)
		gone, leave := context.WithCancel(t.Context())
		leave()
		if f := c.Look(gone); f.Failed {
			t.Fatal(f)
		}
		status.Store(403)
		if f := c.Look(t.Context()); f != (Found{Latest: "0.10.0", Newer: newer, At: now, Failed: true}) {
			t.Fatal(f)
		}
		status.Store(200)
	}
	for _, body := range []string{``, `{}`, `[]`, `[{"tag_name":"pesacast@1.0.0"}]`} {
		from, _ := github(t, &status, body)
		c := &Checker{Version: "0.1.0", Log: logs.New(io.Discard, slog.LevelInfo), Now: time.Now, From: from}
		if f := c.Look(t.Context()); !f.Failed || f.Latest != "" {
			t.Fatal(body, f)
		}
	}
}

type answers func() (*http.Response, error)

func (a answers) RoundTrip(*http.Request) (*http.Response, error) { return a() }

func TestRun(t *testing.T) {
	was := client
	defer func() { client = was }()
	var asked atomic.Int32
	var works, on atomic.Bool
	works.Store(true)
	on.Store(true)
	client = &http.Client{Transport: answers(func() (*http.Response, error) {
		asked.Add(1)
		if !works.Load() {
			return nil, io.ErrUnexpectedEOF
		}
		w := httptest.NewRecorder()
		io.WriteString(w, `[{"tag_name":"pesacast-server@0.4.0"}]`)
		return w.Result(), nil
	})}
	run := func(version string, during func()) {
		synctest.Test(t, func(t *testing.T) {
			ctx, stop := context.WithCancel(t.Context())
			c := &Checker{Version: version, Log: logs.New(io.Discard, slog.LevelInfo), Now: time.Now, On: func(context.Context) (bool, error) { return on.Load(), nil }}
			go c.Run(ctx)
			synctest.Wait()
			during()
			stop()
			synctest.Wait()
		})
	}
	is := func(want int32, when string) {
		t.Helper()
		synctest.Wait()
		if got := asked.Load(); got != want {
			t.Fatalf("%s: asked %d times, not %d", when, got, want)
		}
	}
	run("0.3.0", func() {
		is(1, "at the start")
		time.Sleep(every - time.Minute)
		is(1, "before its time")
		time.Sleep(2 * time.Minute)
		is(2, "after 6 hours")
		on.Store(false)
		time.Sleep(5 * every)
		is(2, "turned off")
		works.Store(false)
		on.Store(true)
		time.Sleep(time.Minute)
		is(3, "turned on")
		time.Sleep(afterFailed + time.Minute)
		is(4, "an hour after it failed")
	})
	asked.Store(0)
	run("dev", func() {
		time.Sleep(3 * every)
		is(0, "a version somebody built")
	})
}
