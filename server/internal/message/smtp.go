package message

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/davidamunga/pesacast/server/internal/deliver"
)

// How to encrypt the connection to an email server.
const (
	StartTLS = "starttls" // usually port 587
	TLS      = "tls"      // usually port 465
	NoTLS    = "none"     // only to a private address, and never with a password
)

const smtpWithin = 30 * time.Second

// SMTP sends email through any provider or server that speaks it.
type SMTP struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Security string `json:"security"`
	Username string `json:"username,omitempty"` // empty for a server that asks for none
	Password string `json:"password,omitempty"`
	From     string `json:"from"` // an address, or a name and an address

	// AllowPrivate is for an email server on the same computer or network. It is the server's own
	// setting, not the owner's.
	AllowPrivate bool `json:"-"`

	roots *x509.CertPool // for tests
}

func (s SMTP) Check() error {
	from, err := mail.ParseAddress(s.From)
	switch {
	case err != nil, !plainAddress(from.Address), strings.ContainsAny(s.From, "\r\n"),
		s.Host == "", strings.ContainsAny(s.Host, " /@\r\n"), s.Port < 1, s.Port > 65535,
		(s.Username == "") != (s.Password == ""):
		return ErrSettings
	}
	switch s.Security {
	case StartTLS, TLS:
		return nil
	case NoTLS:
		if s.AllowPrivate && s.Password == "" {
			return nil
		}
	}
	return ErrSettings
}

// plainAddress refuses addresses that need more than every email server can do, and any that could
// add a line to the headers.
func plainAddress(a string) bool {
	for _, c := range []byte(a) {
		if c <= ' ' || c >= 0x7f {
			return false
		}
	}
	at := strings.LastIndexByte(a, '@')
	return at > 0 && at < len(a)-1 && len(a) <= 254
}

func (s SMTP) SendEmail(ctx context.Context, e Email) Result {
	if s.Check() != nil {
		return failed(ProblemSettings)
	}
	to, err := mail.ParseAddress(e.To)
	if err != nil || to.Address != e.To || !plainAddress(e.To) || e.Subject == "" || strings.ContainsAny(e.Subject, "\r\n") || e.Text == "" {
		return failed(ProblemMessage)
	}
	from, _ := mail.ParseAddress(s.From)

	ctx, cancel := context.WithTimeout(ctx, smtpWithin)
	defer cancel()
	conn, err := deliver.Dialer(s.AllowPrivate, s.Security == NoTLS).DialContext(ctx, "tcp", net.JoinHostPort(s.Host, strconv.Itoa(s.Port)))
	if err != nil {
		return notConnected(err)
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	defer context.AfterFunc(ctx, func() { conn.Close() })()

	secure := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12, RootCAs: s.roots}
	if s.Security == TLS {
		conn = tls.Client(conn, secure)
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return refusal(err)
	}
	if err := c.Hello(from.Address[strings.LastIndexByte(from.Address, '@')+1:]); err != nil {
		return refusal(err)
	}
	if s.Security == StartTLS {
		// Someone in between can hide that the server offers this, so there is no going on without.
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return failed(ProblemInsecure)
		}
		if err := c.StartTLS(secure); err != nil {
			return refusal(err)
		}
	}
	if s.Username != "" {
		_, offers := c.Extension("AUTH")
		var auth smtp.Auth = loginAuth{s.Username, s.Password}
		if offered := strings.Fields(strings.ToUpper(offers)); slices.Contains(offered, "PLAIN") {
			auth = smtp.PlainAuth("", s.Username, s.Password, s.Host)
		} else if !slices.Contains(offered, "LOGIN") {
			return failed(ProblemSignIn)
		}
		if err := c.Auth(auth); err != nil {
			r := refusal(err)
			if r.Status >= 500 {
				r.Problem = ProblemSignIn
			}
			return r
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return refusal(err)
	}
	if err := c.Rcpt(e.To); err != nil {
		return refusal(err)
	}
	w, err := c.Data()
	if err != nil {
		return refusal(err)
	}
	// Nothing counts as sent before the dot at the end, which Close writes.
	if _, err := w.Write(compose(from, e, time.Now())); err != nil {
		return refusal(err)
	}
	if err := w.Close(); err != nil {
		r := refusal(err)
		if r.Status == 0 {
			return failed(ProblemNoReceipt)
		}
		return r
	}
	c.Quit() // the server has it already
	return Result{OK: true, Status: 250}
}

// refusal reads an error from before the server took the message. Codes from 400 to 499 are for now,
// from 500 for good.
func refusal(err error) Result {
	var code *textproto.Error
	if errors.As(err, &code) {
		return Result{Status: code.Code, Problem: ProblemRefused, Again: code.Code >= 400 && code.Code < 500}
	}
	return notConnected(err)
}

func compose(from *mail.Address, e Email, now time.Time) []byte {
	var b bytes.Buffer
	domain := from.Address[strings.LastIndexByte(from.Address, '@')+1:]
	fmt.Fprintf(&b, "From: %s\r\nTo: <%s>\r\nSubject: %s\r\n", from, e.To, mime.QEncoding.Encode("utf-8", e.Subject))
	fmt.Fprintf(&b, "Date: %s\r\nMessage-ID: <%s@%s>\r\n", now.UTC().Format(time.RFC1123Z), rand.Text(), domain)
	// So that out-of-office answers do not come back.
	b.WriteString("Auto-Submitted: auto-generated\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
	q := quotedprintable.NewWriter(&b)
	q.Write([]byte(e.Text))
	q.Close()
	b.WriteString("\r\n")
	return b.Bytes()
}

// loginAuth is for servers that do not offer PLAIN. The standard library leaves it out.
type loginAuth struct{ username, password string }

func (a loginAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS {
		return "", nil, errors.New("no encryption")
	}
	return "LOGIN", nil, nil
}

func (a loginAuth) Next(ask []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch strings.ToLower(strings.TrimRight(string(ask), ": ")) {
	case "username", "user name":
		return []byte(a.username), nil
	case "password":
		return []byte(a.password), nil
	}
	return nil, errors.New("unknown question")
}
