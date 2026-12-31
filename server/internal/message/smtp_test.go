package message

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http/httptest"
	"net/mail"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/davidamunga/pesacast/server/internal/deliver"
)

// mailServer is a small email server that answers as a test tells it to.
type mailServer struct {
	tls      bool              // from the start
	startTLS bool              // offered
	auth     string            // the ways to sign in that it offers
	answers  map[string]string // in place of the usual ones, by command; "." is the end of the message
	drop     string            // hang up instead of answering this

	cert tls.Certificate
	mu   sync.Mutex
	said []string // commands, with a note of whether they were encrypted
	mail string
}

func (m *mailServer) start(t *testing.T) SMTP {
	t.Helper()
	https := httptest.NewTLSServer(nil) // for its certificate, which is good for 127.0.0.1
	t.Cleanup(https.Close)
	m.cert = https.TLS.Certificates[0]
	roots := x509.NewCertPool()
	roots.AddCert(https.Certificate())
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go m.serve(c)
		}
	}()
	how := StartTLS
	if m.tls {
		how = TLS
	}
	return SMTP{Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, Security: how, From: "Mama Njeri Stores <pay@example.com>", AllowPrivate: true, roots: roots}
}

func (m *mailServer) serve(c net.Conn) {
	defer func() { c.Close() }()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	encrypted := m.tls
	if m.tls {
		c = tls.Server(c, &tls.Config{Certificates: []tls.Certificate{m.cert}})
	}
	in := bufio.NewReader(c)
	say := func(s string) { io.WriteString(c, s+"\r\n") }
	line := func() string { s, _ := in.ReadString('\n'); return strings.TrimRight(s, "\r\n") }
	say("220 hello")
	for {
		s := line()
		if s == "" {
			return
		}
		m.mu.Lock()
		if encrypted {
			m.said = append(m.said, "tls "+s)
		} else {
			m.said = append(m.said, "plain "+s)
		}
		m.mu.Unlock()
		verb := strings.ToUpper(strings.Fields(s)[0])
		if m.drop == verb {
			return
		}
		if a := m.answers[verb]; a != "" {
			say(a)
			continue
		}
		switch verb {
		case "EHLO":
			say("250-hello") // the first line is only a greeting
			if m.startTLS && !encrypted {
				say("250-STARTTLS")
			}
			if m.auth != "" {
				say("250-AUTH " + m.auth)
			}
			say("250 8BITMIME")
		case "STARTTLS":
			say("220 go")
			c = tls.Server(c, &tls.Config{Certificates: []tls.Certificate{m.cert}})
			in, encrypted = bufio.NewReader(c), true
		case "AUTH":
			ok := s == "AUTH PLAIN "+base64.StdEncoding.EncodeToString([]byte("\x00njeri\x00s3cret"))
			if s == "AUTH LOGIN" {
				say("334 VXNlcm5hbWU6")
				user := line()
				say("334 UGFzc3dvcmQ6")
				ok = user == "bmplcmk=" && line() == "czNjcmV0"
			}
			if ok {
				say("235 in")
			} else {
				say("535 wrong")
			}
		case "DATA":
			say("354 go")
			var all strings.Builder
			for s := line(); s != "."; s = line() {
				all.WriteString(strings.TrimPrefix(s, ".") + "\r\n")
			}
			if m.drop == "." {
				return
			}
			if a := m.answers["."]; a != "" {
				say(a)
				continue
			}
			m.mu.Lock()
			m.mail = all.String()
			m.mu.Unlock()
			say("250 taken")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

var hello = Email{To: "owner@example.com", Subject: "Malipo ✓", Text: "Habari, Zoë.\n.\nBye"}

func TestAnEmailArrivesAsWritten(t *testing.T) {
	for name, m := range map[string]*mailServer{
		"starttls, plain": {startTLS: true, auth: "PLAIN LOGIN"},
		"starttls, login": {startTLS: true, auth: "LOGIN"},
		"tls":             {tls: true, auth: "PLAIN"},
	} {
		t.Run(name, func(t *testing.T) {
			s := m.start(t)
			s.Username, s.Password = "njeri", "s3cret"
			if r := s.SendEmail(t.Context(), hello); !r.OK {
				t.Fatalf("%+v", r)
			}
			m.mu.Lock()
			defer m.mu.Unlock()
			for _, x := range m.said {
				if strings.HasPrefix(x, "plain ") && x != "plain EHLO example.com" && x != "plain STARTTLS" {
					t.Errorf("sent without encryption: %s", x)
				}
			}
			got, err := mail.ReadMessage(strings.NewReader(m.mail))
			if err != nil {
				t.Fatal(err)
			}
			subject, _ := new(mime.WordDecoder).DecodeHeader(got.Header.Get("Subject"))
			text, _ := io.ReadAll(quotedprintable.NewReader(got.Body))
			if subject != hello.Subject || strings.TrimRight(strings.ReplaceAll(string(text), "\r\n", "\n"), "\n") != hello.Text {
				t.Errorf("subject %q, text %q", subject, text)
			}
			from, err := got.Header.AddressList("From")
			if err != nil || from[0].Name != "Mama Njeri Stores" || from[0].Address != "pay@example.com" {
				t.Errorf("from %v, %v", from, err)
			}
			if _, err := got.Header.Date(); err != nil || got.Header.Get("Message-ID") == "" {
				t.Errorf("no date or id: %v", got.Header)
			}
		})
	}
}

func TestAnEmailThatWasNotSentSaysWhy(t *testing.T) {
	for name, c := range map[string]struct {
		server *mailServer
		change func(*SMTP)
		want   Result
	}{
		"hides starttls":    {server: &mailServer{auth: "PLAIN"}, want: Result{Problem: ProblemInsecure}},
		"wrong password":    {server: &mailServer{startTLS: true, auth: "PLAIN"}, change: func(s *SMTP) { s.Password = "no" }, want: Result{Status: 535, Problem: ProblemSignIn}},
		"cannot sign in":    {server: &mailServer{startTLS: true, auth: "XOAUTH2"}, want: Result{Problem: ProblemSignIn}},
		"sign in later":     {server: &mailServer{startTLS: true, auth: "PLAIN", answers: map[string]string{"AUTH": "454 busy"}}, want: Result{Status: 454, Problem: ProblemRefused, Again: true}},
		"nobody there":      {server: &mailServer{startTLS: true, auth: "PLAIN", answers: map[string]string{"RCPT": "550 who"}}, want: Result{Status: 550, Problem: ProblemRefused}},
		"mailbox is full":   {server: &mailServer{startTLS: true, auth: "PLAIN", answers: map[string]string{"RCPT": "452 full"}}, want: Result{Status: 452, Problem: ProblemRefused, Again: true}},
		"refuses the text":  {server: &mailServer{startTLS: true, auth: "PLAIN", answers: map[string]string{".": "554 spam"}}, want: Result{Status: 554, Problem: ProblemRefused}},
		"gone before":       {server: &mailServer{startTLS: true, auth: "PLAIN", drop: "MAIL"}, want: Result{Problem: deliver.ProblemUnreachable, Again: true}},
		"gone after":        {server: &mailServer{startTLS: true, auth: "PLAIN", drop: "."}, want: Result{Problem: ProblemNoReceipt}},
		"wrong certificate": {server: &mailServer{startTLS: true, auth: "PLAIN"}, change: func(s *SMTP) { s.roots = x509.NewCertPool() }, want: Result{Problem: deliver.ProblemCertificate}},
		"private address":   {server: &mailServer{startTLS: true, auth: "PLAIN"}, change: func(s *SMTP) { s.AllowPrivate = false }, want: Result{Problem: deliver.ProblemNotAllowed}},
	} {
		t.Run(name, func(t *testing.T) {
			s := c.server.start(t)
			s.Username, s.Password = "njeri", "s3cret"
			if c.change != nil {
				c.change(&s)
			}
			if got := s.SendEmail(t.Context(), hello); got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
			if name == "hides starttls" {
				for _, x := range c.server.said {
					if strings.Contains(x, "AUTH") {
						t.Error("the password went out without encryption")
					}
				}
			}
		})
	}
}

func TestAnEmailServerOnThisNetworkNeedsNoPassword(t *testing.T) {
	m := &mailServer{}
	s := m.start(t)
	s.Security = NoTLS
	if r := s.SendEmail(t.Context(), hello); !r.OK {
		t.Errorf("%+v", r)
	}
	s.AllowPrivate = false
	if s.Check() == nil {
		t.Error("no encryption over the internet")
	}
	s.AllowPrivate, s.Username, s.Password = true, "njeri", "s3cret"
	if s.Check() == nil {
		t.Error("a password without encryption")
	}
}

func TestEmailsCannotAddHeaders(t *testing.T) {
	good := SMTP{Host: "smtp.example.com", Port: 587, Security: StartTLS, From: "pay@example.com"}
	if good.Check() != nil {
		t.Fatal("the good one is refused")
	}
	for name, change := range map[string]func(*SMTP, *Email){
		"subject":      func(_ *SMTP, e *Email) { e.Subject = "Hi\r\nBcc: x@example.com" },
		"to":           func(_ *SMTP, e *Email) { e.To = "a@example.com\r\nBcc: x@example.com" },
		"two people":   func(_ *SMTP, e *Email) { e.To = "a@example.com, b@example.com" },
		"a name":       func(_ *SMTP, e *Email) { e.To = "A <a@example.com>" },
		"no text":      func(_ *SMTP, e *Email) { e.Text = "" },
		"from":         func(s *SMTP, _ *Email) { s.From = "pay@example.com\r\nBcc: x@example.com" },
		"host":         func(s *SMTP, _ *Email) { s.Host = "smtp.example.com/x" },
		"port":         func(s *SMTP, _ *Email) { s.Port = 0 },
		"security":     func(s *SMTP, _ *Email) { s.Security = "" },
		"no password":  func(s *SMTP, _ *Email) { s.Username = "njeri" },
		"letters like": func(_ *SMTP, e *Email) { e.To = "zoë@example.com" },
	} {
		s, e := good, hello
		change(&s, &e)
		if r := s.SendEmail(t.Context(), e); r != failed(ProblemMessage) && r != failed(ProblemSettings) {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestAnEmailStopsWhenAsked(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0") // takes the call and says nothing
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	s := SMTP{Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, Security: StartTLS, From: "pay@example.com", AllowPrivate: true}
	began := time.Now()
	if r := s.SendEmail(ctx, hello); r.OK || !r.Again || time.Since(began) > 5*time.Second {
		t.Errorf("%+v after %v", r, time.Since(began))
	}
}
