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
	"syscall"
	"time"

	"github.com/davidamunga/pesacast/server/internal/api"
	"github.com/davidamunga/pesacast/server/internal/config"
	"github.com/davidamunga/pesacast/server/internal/logs"
	"github.com/davidamunga/pesacast/server/internal/store"
)

// Set by the build from package.json.
var version = "dev"

const usage = `The self-hosted PesaCast server.

Usage: pesacast-server <command>

  serve      Start the server
  version    Print the version

Settings come from the environment:
  PESACAST_LISTEN           Address and port to listen on (default 127.0.0.1:8080)
  PESACAST_DATA_DIR         Folder for the database and key (default ./data)
  PESACAST_DATABASE_URL     A postgres:// address, to use Postgres instead of SQLite
  PESACAST_SECRET_KEY_FILE  Key for stored secrets (default secret.key in the data folder).
                            Back it up apart from the database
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
	}
	switch command {
	case "serve":
		if err := serve(ctx, environ, stderr); err != nil {
			fmt.Fprintln(stderr, "pesacast-server:", err)
			return 1
		}
		return 0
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

func serve(ctx context.Context, environ []string, stderr io.Writer) error {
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
	db, err := store.Open(starting, store.Options{DataDir: cfg.DataDir, DatabaseURL: cfg.DatabaseURL, KeyFile: cfg.SecretKeyFile})
	if err != nil {
		return err
	}
	defer db.Close()

	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("could not start listening (is another program using the port?): %w", err)
	}
	srv := &http.Server{
		Handler:  api.New(log, db.Ping),
		ErrorLog: logs.ForHTTP(log),
		// No write timeout: live pages and phones will hold a connection open for hours.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
	log.Info("started", "version", version, "listen", ln.Addr().String(), "database", database(cfg))

	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	log.Info("stopping")
	bye, cancel := context.WithTimeout(context.Background(), stopWithin)
	defer cancel()
	if err := srv.Shutdown(bye); err != nil {
		srv.Close()
		if !errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		log.Warn("some requests did not finish in time")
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
