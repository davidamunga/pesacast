// Command pesacast-server is the self-hosted PesaCast server.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/davidamunga/pesacast/server/internal/alerts"
	"github.com/davidamunga/pesacast/server/internal/api"
	"github.com/davidamunga/pesacast/server/internal/config"
	"github.com/davidamunga/pesacast/server/internal/deliver"
	"github.com/davidamunga/pesacast/server/internal/ingest"
	"github.com/davidamunga/pesacast/server/internal/logs"
	"github.com/davidamunga/pesacast/server/internal/message"
	"github.com/davidamunga/pesacast/server/internal/store"
	"github.com/davidamunga/pesacast/server/internal/updates"
	"github.com/davidamunga/pesacast/server/ui"
)

// Set by the build from package.json.
var version = "dev"

const usage = `The self-hosted PesaCast server.

Usage: pesacast-server <command>

  serve        Start the server
  number add   Add an M-PESA number, and print what its phone needs
      --business "Mama Njeri Stores"   made if there is none with this name
      --name "Till A"
      --phone 0712345678
  setup-link   Print a new link for setting up PesaCast
  reset-owner  Print a link that sets a new password for the owner
      --email jane@example.com         needed if there are several owners
  backup       Make a backup now. The server also makes one every night
  restore      Put a backup in the place of the database. Stop the server first
      pesacast-2026-12-29-0300.db      a file, or the name of one that the server keeps
      --key secret.key                 the key that belongs to it, if this server has another
      --new-key                        if that key is lost. Every phone must be connected again
  health       Check that the server on this computer works
  version      Print the version

Settings come from the environment:
  PESACAST_LISTEN           Address and port to listen on (default 127.0.0.1:8080)
  PESACAST_PUBLIC_URL       Where phones reach the server, like https://pay.example.co.ke
  PESACAST_DATA_DIR         Folder for the database and key (default ./data)
  PESACAST_DATABASE_URL     A postgres:// address, to use Postgres instead of SQLite
  PESACAST_SECRET_KEY_FILE  Key for stored secrets (default secret.key in the data folder).
                            Back it up apart from the database
  PESACAST_TRUSTED_PROXIES  Proxies on other computers that may say where a request came from
  PESACAST_ALLOW_PRIVATE_WEBHOOKS
                            true to let webhooks go to this computer and its network
  PESACAST_HTTPS            true to serve the public address on ports 443 and 80, with a
                            certificate from Let's Encrypt. Not with a proxy in front
  PESACAST_ACME_DIRECTORY   Another place to get the certificate, for tests
`

// Docker gives a container 10 seconds to stop before it kills it.
const stopWithin = 8 * time.Second

// Updating the tables of a large database can take a while.
const startWithin = 10 * time.Minute

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Environ(), os.Stdout, os.Stderr))
}

// run returns the exit code: 0 for success, 1 for a failure, 2 for a wrong command.
func run(ctx context.Context, args, environ []string, stdout, stderr io.Writer) int {
	command := ""
	if len(args) == 1 {
		command = args[0]
	} else if len(args) > 2 && args[0] == "number" && args[1] == "add" {
		command = "number add"
	} else if len(args) > 0 && (args[0] == "reset-owner" || args[0] == "restore") {
		command = args[0]
	}
	finish := func(err error) int {
		if err == nil {
			return 0
		}
		fmt.Fprintln(stderr, "pesacast-server:", err)
		return 1
	}
	switch command {
	case "serve":
		return finish(serve(ctx, environ, stdout, stderr))
	case "number add":
		return finish(addNumber(ctx, args[2:], environ, stdout))
	case "setup-link":
		return finish(newSetupLink(ctx, environ, stdout))
	case "reset-owner":
		return finish(resetOwner(ctx, args[1:], environ, stdout))
	case "backup":
		return finish(backUpNow(ctx, environ, stdout))
	case "restore":
		return finish(restore(ctx, args[1:], environ, stdout))
	case "health":
		return finish(health(ctx, environ))
	case "version", "--version":
		fmt.Fprintf(stdout, "pesacast-server %s (%s, %s/%s)\n", version, runtime.Version(), runtime.GOOS, runtime.GOARCH)
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	}
	fmt.Fprint(stderr, usage)
	return 2
}

func serve(ctx context.Context, environ []string, stdout, stderr io.Writer) error {
	cfg, unknown, err := config.Load(environ)
	if err != nil {
		return err
	}
	log := logs.New(stderr, slog.LevelInfo)
	for _, name := range unknown {
		log.Warn("this setting is not known and is ignored", "setting", name)
	}

	starting, cancel := context.WithTimeout(ctx, startWithin)
	defer cancel()
	db, err := store.Open(starting, options(cfg))
	if err != nil {
		return err
	}
	defer db.Close()
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("could not start listening (is another program using the port?): %w", err)
	}
	sender := &deliver.Sender{Store: db, Log: log, Version: version, AllowPrivate: cfg.AllowPrivateWebhooks, Now: time.Now}
	alerting := &alerts.Runner{Store: db, Log: log, Now: time.Now, Mail: message.Service{Store: db, AllowPrivate: cfg.AllowPrivateWebhooks, Now: time.Now}}
	newer := &updates.Checker{Version: version, Log: log, Now: time.Now, On: db.ChecksForUpdates}
	handler, err := api.New(api.Options{
		Log: log, Deliver: sender, In: &ingest.Handler{Store: db, Log: log, Now: time.Now}, Store: db, Pages: ui.Handler(),
		Version: version, Updates: newer, PublicURL: cfg.PublicURL, Proxies: cfg.TrustedProxies, Now: time.Now, Stopping: ctx.Done(),
	})
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:  handler,
		ErrorLog: logs.ForHTTP(log),
		// No write timeout: live pages and phones will hold a connection open for hours.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
	var public *secure
	if cfg.HTTPS {
		if public, err = openHTTPS(cfg, handler, log); err != nil {
			ln.Close()
			return err
		}
	}
	log.Info("started", "version", version, "listen", ln.Addr().String(), "database", database(cfg))
	if err := offerSetup(ctx, db, cfg, stdout); err != nil {
		log.Error("could not make a setup link", "error", err)
	}

	working, stopWork := context.WithCancel(ctx)
	var work sync.WaitGroup
	work.Go(func() { sender.Run(working) })
	work.Go(func() { alerting.Run(working) })
	work.Go(func() { tidy(working, db, log) })
	work.Go(func() { backUpNightly(working, db, log) })
	work.Go(func() { newer.Run(working) })
	defer work.Wait() // before the database closes
	defer stopWork()

	servers := []*http.Server{srv}
	failed := make(chan error, 3) // one for each, so that none waits to say it stopped
	go func() { failed <- srv.Serve(ln) }()
	if public != nil {
		servers = append(servers, public.https, public.http)
		go func() { failed <- public.https.ServeTLS(public.onHTTPS, "", "") }()
		go func() { failed <- public.http.Serve(public.onHTTP) }()
	}
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	log.Info("stopping")
	bye, cancel := context.WithTimeout(context.Background(), stopWithin)
	defer cancel()
	for _, s := range servers {
		if err := s.Shutdown(bye); err != nil {
			s.Close()
			if !errors.Is(err, context.DeadlineExceeded) {
				return err
			}
			log.Warn("some requests did not finish in time")
		}
	}
	log.Info("stopped")
	return nil
}

func database(cfg config.Config) string {
	if cfg.DatabaseURL != "" {
		return "postgres"
	}
	return "sqlite"
}

func options(cfg config.Config) store.Options {
	return store.Options{DataDir: cfg.DataDir, DatabaseURL: cfg.DatabaseURL, KeyFile: cfg.SecretKeyFile}
}

// Messages are kept as they came for this long, to look into problems, and so is what alerts sent.
// Payments are kept.
const keepMessages = 30 * 24 * time.Hour

func tidy(ctx context.Context, db *store.Store, log *slog.Logger) {
	for {
		if err := db.DeleteRawEvents(ctx, time.Now().Add(-keepMessages)); err != nil && ctx.Err() == nil {
			log.Error("could not delete old messages", "error", err)
		}
		if err := db.DeleteAlertMessages(ctx, time.Now().Add(-keepMessages)); err != nil && ctx.Err() == nil {
			log.Error("could not delete what alerts sent long ago", "error", err)
		}
		if err := db.DeleteEnded(ctx, time.Now()); err != nil && ctx.Err() == nil {
			log.Error("could not delete old sessions", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}
