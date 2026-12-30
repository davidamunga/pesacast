package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/davidamunga/pesacast/server/internal/config"
	"github.com/davidamunga/pesacast/server/internal/store"
)

const (
	lookForBackup   = 5 * time.Minute // often, because a computer that slept does not wake at 3 AM
	afterFailedCopy = time.Hour
)

func backUpNightly(ctx context.Context, db *store.Store, log *slog.Logger) {
	for {
		wait := lookForBackup
		need, err := db.NeedsBackup(time.Now())
		if err == nil && need {
			var b store.Backup
			if b, err = db.Backup(ctx, time.Now()); err == nil {
				log.Info("a backup was made", "bytes", b.Size)
			}
		}
		if err != nil && ctx.Err() == nil {
			wait = afterFailedCopy
			if errors.Is(err, store.ErrNoSpace) {
				log.Error("there is not enough free space for a backup")
			} else {
				log.Error("could not make a backup", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func backUpNow(ctx context.Context, environ []string, stdout io.Writer) error {
	db, cfg, err := visit(ctx, environ)
	if err != nil {
		return err
	}
	defer db.Close()
	b, err := db.Backup(ctx, time.Now())
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, `Made a backup: %s

Copy it to another computer. Also keep a copy of the key file, apart from it: %s
`, filepath.Join(cfg.DataDir, "backups", b.Name), cfg.SecretKeyFile)
	return err
}

func restore(ctx context.Context, args, environ []string, stdout io.Writer) error {
	const how = "restore needs one backup file, like: pesacast-server restore pesacast-2026-12-29-0300.db"
	flags := flag.NewFlagSet("restore", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // run prints the error
	key := flags.String("key", "", "")
	newKey := flags.Bool("new-key", false, "")
	// The file may come before or after the options.
	from := ""
	for rest := args; ; {
		if err := flags.Parse(rest); err != nil {
			return err
		}
		if flags.NArg() == 0 {
			break
		}
		if from != "" {
			return errors.New(how)
		}
		from, rest = flags.Arg(0), flags.Args()[1:]
	}
	if from == "" {
		return errors.New(how)
	}
	if *key != "" && *newKey {
		return errors.New("use --key or --new-key, not both")
	}
	cfg, _, err := config.Load(environ)
	if err != nil {
		return err
	}
	done, err := store.Restore(ctx, options(cfg), store.RestoreOptions{From: from, KeyFile: *key, NewKey: *newKey}, time.Now())
	if err != nil {
		if done.Old != "" {
			return fmt.Errorf("%w. What was there before is in %s", err, done.Old)
		}
		return err
	}
	fmt.Fprintf(stdout, "Restored %s. Start the server again.\n\nEveryone has to sign in again.\n", filepath.Base(from))
	if done.OldSchema != "" {
		fmt.Fprintf(stdout, `
What was there before is in Postgres, in the schema %s
Payments that came after the backup are only there. Delete it when you are sure that you do not need it.
`, done.OldSchema)
		if done.Old != "" {
			fmt.Fprintf(stdout, "Its key is in %s\n", done.Old)
		}
	} else if done.Old != "" {
		fmt.Fprintf(stdout, `
What was there before is in %s
Payments that came after the backup are only there. Delete it when you are sure that you do not need it.
`, done.Old)
	}
	if done.Disconnected {
		fmt.Fprint(stdout, "\nThe server has a new key, so no phone is connected any more. Connect each one again on the Numbers page.\n")
	} else {
		fmt.Fprint(stdout, "\nIf you replaced a phone or removed a number after the backup, do it again: the old phone is connected again.\n")
	}
	if done.KeysRemoved {
		fmt.Fprint(stdout, "\nThe API keys were removed, because one that you removed after the backup would work again. Make new ones on the Integrations page.\n")
	}
	return nil
}

// publicAddress is where phones reach the server, or empty. The one in the environment wins.
func publicAddress(ctx context.Context, db *store.Store, cfg config.Config) (string, error) {
	if cfg.PublicURL != "" {
		return cfg.PublicURL, nil
	}
	return db.PublicAddress(ctx)
}

// webAddress is where to open the admin, as far as we know.
func webAddress(ctx context.Context, db *store.Store, cfg config.Config) string {
	address, _ := publicAddress(ctx, db, cfg) // without it, the next best will do
	return cmp.Or(address, "http://"+localAddress(cfg))
}
