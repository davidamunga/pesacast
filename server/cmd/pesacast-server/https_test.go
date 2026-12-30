package main

import (
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/acme"

	"github.com/davidamunga/pesacast/server/internal/config"
	"github.com/davidamunga/pesacast/server/internal/logs"
)

func TestPort80NeverRedirectsAPayment(t *testing.T) {
	httpsPort, httpPort = "127.0.0.1:0", "127.0.0.1:0"
	t.Cleanup(func() { httpsPort, httpPort = ":443", ":80" })
	cfg := config.Config{PublicURL: "https://pay.example.co.ke", DataDir: t.TempDir()}
	s, err := openHTTPS(cfg, http.NotFoundHandler(), logs.New(io.Discard, slog.LevelInfo))
	if err != nil {
		t.Fatal(err)
	}
	go s.http.Serve(s.onHTTP)
	go s.https.ServeTLS(s.onHTTPS, "", "")
	t.Cleanup(func() { s.http.Close(); s.https.Close() })

	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for method, want := range map[string]int{"GET": http.StatusFound, "POST": http.StatusBadRequest} {
		req, _ := http.NewRequest(method, "http://"+s.onHTTP.Addr().String()+"/in/num_1", strings.NewReader("{}"))
		req.Host = "pay.example.co.ke"
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("%s: %d, not %d", method, res.StatusCode, want)
		}
	}
	// It must not ask for a certificate for any name that somebody sends.
	if c, err := tls.Dial("tcp", s.onHTTPS.Addr().String(), &tls.Config{ServerName: "other.example.com"}); err == nil {
		c.Close()
		t.Error("another name got a certificate")
	}
}

func TestSaysWhenThePortForHTTPSIsTaken(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	httpsPort, httpPort = "127.0.0.1:0", taken.Addr().String()
	t.Cleanup(func() { httpsPort, httpPort = ":443", ":80" })
	_, err = openHTTPS(config.Config{PublicURL: "https://pay.example.co.ke"}, nil, logs.New(io.Discard, slog.LevelInfo))
	if err == nil || !strings.Contains(err.Error(), "port 80") {
		t.Fatal(err)
	}
}

func hello(name string, protocols ...string) *tls.ClientHelloInfo {
	return &tls.ClientHelloInfo{ServerName: name, SupportedProtos: protocols}
}

func TestWaitsLongerAfterEachFailedCertificate(t *testing.T) {
	now, asked, log := time.Now(), 0, &output{}
	var fail error = &acme.AuthorizationError{}
	p := &patient{host: "pay.example.co.ke", log: logs.New(log, slog.LevelInfo), now: func() time.Time { return now },
		get: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { asked++; return &tls.Certificate{}, fail }}
	ask := func(name string, protocols ...string) error {
		_, err := p.certificate(hello(name, protocols...))
		return err
	}
	for _, wait := range []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 15 * time.Minute} {
		before := asked
		ask("pay.example.co.ke")
		now = now.Add(wait - time.Second)
		if err := ask("Pay.example.co.ke"); asked != before+1 || !errors.Is(err, errWaiting) {
			t.Fatalf("asked %d times within %s: %v", asked-before, wait, err)
		}
		now = now.Add(2 * time.Second)
	}
	if !strings.Contains(log.String(), "check the DNS record") {
		t.Error(log)
	}

	ask("pay.example.co.ke")
	before := asked
	if ask("pay.example.co.ke", acme.ALPNProto); asked != before+1 {
		t.Error("the issuer's own check had to wait")
	}
	now, fail = now.Add(time.Hour), nil
	if err := ask("pay.example.co.ke"); err != nil || p.failures != 0 {
		t.Error("did not recover", err)
	}
}
