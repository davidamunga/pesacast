package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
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
	cfg, _, err := config.Load(environ)
	if err != nil {
		return err
	}
	o := options(cfg)
	o.Visit = true
	db, err := store.Open(ctx, o)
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
	host, port, err := net.SplitHostPort(cfg.Listen)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "localhost"
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+"/healthz", nil)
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
