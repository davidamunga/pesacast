// Package api is the server's HTTP side: every request enters through New.
package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"path"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/davidamunga/pesacast/server/internal/auth"
	"github.com/davidamunga/pesacast/server/internal/deliver"
	"github.com/davidamunga/pesacast/server/internal/store"
	"github.com/davidamunga/pesacast/server/internal/updates"
)

type Options struct {
	Log     *slog.Logger
	In      http.Handler // takes payments
	Store   *store.Store
	Deliver *deliver.Sender // tests webhooks
	Pages   http.Handler    // the admin's pages
	Version string
	Updates *updates.Checker
	// PublicURL is the server's own address from the environment, or empty.
	PublicURL string
	// Proxies are believed when they say where a request came from.
	Proxies []netip.Prefix
	Now     func() time.Time // time.Now, except in tests
	// Stopping is closed when the server stops, to end live pages. They would hold it up.
	Stopping <-chan struct{}
}

// New returns the handler for everything the server answers.
func New(o Options) (http.Handler, error) {
	from := &visitors{proxies: o.Proxies, log: o.Log}
	admin, err := newAdmin(o, from)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz(o.Log, o.Store.Ping))
	mux.Handle("/api/", admin)
	mux.Handle("/v1/", newPublic(o, from))
	mux.Handle("POST /connect", newConnect(o, from))
	mux.Handle("/", o.Pages)
	in := refusals(from, &auth.Limit{Burst: 100, Every: time.Second}, o.Now, o.In)
	return observe(o.Log, headers(payments(in, mux))), nil
}

func healthz(log *slog.Logger, ping func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := ping(ctx); err != nil {
			log.Error("the database does not answer", "error", err)
			http.Error(w, "not working", http.StatusServiceUnavailable)
			return
		}
		io.WriteString(w, "ok\n")
	}
}

// payments sends everything that starts with /in to its handler before the router sees it. The router
// answers an untidy path with a redirect or 404, and the phone app deletes a payment that gets either.
func payments(in, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p := path.Clean("/" + r.URL.Path); p != "/in" && !strings.HasPrefix(p, "/in/") {
			next.ServeHTTP(w, r)
			return
		}
		r.Pattern = "/in/"
		in.ServeHTTP(w, r)
	})
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

// observe logs each request by route, never by address, and turns a panic into a 500.
func observe(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &recorder{ResponseWriter: w}
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				// The panic's value could hold a payment, so only its place is logged.
				log.Error("a request crashed", "at", crashSite(), "route", route(r))
				if rec.status == 0 {
					http.Error(rec, "Something went wrong on the server.", http.StatusInternalServerError)
				}
			}
			if rec.status == 0 {
				rec.status = http.StatusOK
			}
			level := slog.LevelInfo
			if r.Pattern == "GET /healthz" || r.Pattern == "/" {
				level = slog.LevelDebug // asked every few seconds by Docker, or a page and its files
			}
			log.Log(r.Context(), level, "request", "method", method(r.Method), "route", route(r),
				"status", rec.status, "ms", time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(rec, r)
	})
}

// route is the pattern that matched. The path itself is not logged: it can hold a one-time code.
func route(r *http.Request) string {
	if r.Pattern == "" {
		return "none"
	}
	return r.Pattern
}

func method(m string) string {
	switch m {
	case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS":
		return m
	}
	return "other"
}

func crashSite() string {
	pc := make([]uintptr, 32)
	frames := runtime.CallersFrames(pc[:runtime.Callers(3, pc)])
	for {
		f, more := frames.Next()
		if !strings.HasPrefix(f.Function, "runtime.") && f.Function != "" {
			return f.Function + ":" + strconv.Itoa(f.Line)
		}
		if !more {
			return "unknown"
		}
	}
}

// recorder remembers the status. Unwrap keeps streaming and WebSockets working through it.
type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *recorder) WriteHeader(code int) {
	if r.status == 0 && code >= 200 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}
