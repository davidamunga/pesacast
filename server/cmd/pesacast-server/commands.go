package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/davidamunga/pesacast/server/internal/config"
	"github.com/davidamunga/pesacast/server/internal/store"
)

// addNumber works whether or not the server is running.
func addNumber(ctx context.Context, args, environ []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("number add", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // run prints the error
	business := flags.String("business", "", "")
	name := flags.String("name", "", "")
	phone := flags.String("phone", "", "")
	if err := flags.Parse(args); err != nil {
		return err
	}
	for _, v := range []*string{business, name, phone} {
		if *v = strings.TrimSpace(*v); *v == "" || flags.NArg() > 0 {
			return errors.New(`number add needs --business, --name and --phone, with quotes around anything that has spaces`)
		}
	}
	db, cfg, err := visit(ctx, environ)
	if err != nil {
		return err
	}
	defer db.Close()

	to, isNew, err := findBusiness(ctx, db, *business)
	if err != nil {
		return err
	}
	number, err := db.AddNumber(ctx, to.ID, *name, *phone)
	if err != nil {
		return err
	}
	sender, err := db.AddSender(ctx, to.ID, number.ID)
	if err != nil {
		return err
	}

	where := "to"
	if isNew {
		where = "to a new business,"
	}
	address := cfg.PublicURL
	if address == "" {
		address = "https://YOUR-ADDRESS"
	}
	_, err = fmt.Fprintf(stdout, `Added %s %s %s.

On the phone that gets its M-PESA messages, open PesaCast, then
Destinations > Your server, and enter:

  Address         %s/in/%s
  Access token    %s
  Signing secret  %s

They are shown only now.
`, number.Name, where, to.Name, address, number.ID, sender.Token, sender.Secret)
	return err
}

// visit opens the database for a short command, beside a running server if there is one.
func visit(ctx context.Context, environ []string) (*store.Store, config.Config, error) {
	cfg, _, err := config.Load(environ)
	if err != nil {
		return nil, cfg, err
	}
	o := options(cfg)
	o.Visit = true
	db, err := store.Open(ctx, o)
	return db, cfg, err
}

// offerSetup prints a link that makes its reader the owner, as long as there is none. It goes to
// stdout and not to the log, which must never hold a secret. The code comes after the #, so it does
// not reach the log of a proxy either.
func offerSetup(ctx context.Context, db *store.Store, cfg config.Config, stdout io.Writer) error {
	ready, err := db.IsSetUp(ctx)
	if err != nil || ready {
		return err
	}
	code, err := db.NewSetupLink(ctx, time.Now())
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, `
Set up PesaCast in your browser:

  %s/setup#%s

The link works once, within 24 hours. Whoever opens it becomes the owner.

`, webAddress(cfg), code)
	return err
}

func newSetupLink(ctx context.Context, environ []string, stdout io.Writer) error {
	db, cfg, err := visit(ctx, environ)
	if err != nil {
		return err
	}
	defer db.Close()
	ready, err := db.IsSetUp(ctx)
	if err != nil {
		return err
	}
	if ready {
		return errors.New("PesaCast is already set up. If you cannot sign in, run: pesacast-server reset-owner")
	}
	return offerSetup(ctx, db, cfg, stdout)
}

// resetOwner needs no password: whoever can run it could change the database as well.
func resetOwner(ctx context.Context, args, environ []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("reset-owner", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // run prints the error
	email := flags.String("email", "", "")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return errors.New("reset-owner takes only --email")
	}
	db, cfg, err := visit(ctx, environ)
	if err != nil {
		return err
	}
	defer db.Close()
	owners, err := db.Owners(ctx)
	if err != nil {
		return err
	}
	if len(owners) == 0 {
		return errors.New("PesaCast is not set up yet. Run: pesacast-server setup-link")
	}
	if want := strings.TrimSpace(*email); want != "" {
		owners = slices.DeleteFunc(owners, func(p store.Person) bool { return !strings.EqualFold(p.Email, want) })
		if len(owners) == 0 {
			return errors.New("no owner has that email")
		}
	}
	if len(owners) > 1 {
		return errors.New("there are several owners. Say which one with --email")
	}
	code, err := db.NewResetLink(ctx, owners[0].ID, time.Now())
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, `Set a new password for %s:

  %s/reset#%s

The link works once, within 24 hours. It also signs them out everywhere else.
`, owners[0].Email, webAddress(cfg), code)
	return err
}

// webAddress is where to open the admin, as far as we know.
func webAddress(cfg config.Config) string {
	if cfg.PublicURL != "" {
		return cfg.PublicURL
	}
	return "http://" + localAddress(cfg)
}

func localAddress(cfg config.Config) string {
	host, port, _ := net.SplitHostPort(cfg.Listen) // checked by config
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "localhost"
	}
	return net.JoinHostPort(host, port)
}

func findBusiness(ctx context.Context, db *store.Store, name string) (b store.Business, isNew bool, err error) {
	all, err := db.Businesses(ctx)
	if err != nil {
		return b, false, err
	}
	for _, b := range all {
		if strings.EqualFold(b.Name, name) {
			return b, false, nil
		}
	}
	b, err = db.CreateBusiness(ctx, name)
	return b, true, err
}

// health is for Docker, whose image has no curl.
func health(ctx context.Context, environ []string) error {
	cfg, _, err := config.Load(environ)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+localAddress(cfg)+"/healthz", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return errors.New("the server does not answer")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("the server runs, but its database does not answer")
	}
	return nil
}
