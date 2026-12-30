package main

import (
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"

	"github.com/davidamunga/pesacast/server/internal/config"
	"github.com/davidamunga/pesacast/server/internal/logs"
)

// Variables, so that tests need no rights to the real ports.
var httpsPort, httpPort = ":443", ":80"

// secure serves the public address over HTTPS with a certificate that it gets by itself. The
// ordinary listener stays, for the health check and for commands on this computer.
type secure struct {
	https, http     *http.Server
	onHTTPS, onHTTP net.Listener
}

func openHTTPS(cfg config.Config, handler http.Handler, log *slog.Logger) (*secure, error) {
	address, err := url.Parse(cfg.PublicURL)
	if err != nil {
		return nil, err
	}
	manager := &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		HostPolicy: autocert.HostWhitelist(address.Hostname()),
		Cache:      autocert.DirCache(filepath.Join(cfg.DataDir, "certificates")),
	}
	if cfg.ACMEDirectory != "" {
		manager.Client = &acme.Client{DirectoryURL: cfg.ACMEDirectory}
	}
	settings := manager.TLSConfig()
	settings.MinVersion = tls.VersionTLS12
	settings.GetCertificate = (&patient{get: manager.GetCertificate, host: address.Hostname(), log: log, now: time.Now}).certificate

	server := func(h http.Handler) *http.Server {
		// No write timeout, as for the ordinary listener.
		return &http.Server{
			Handler: h, ErrorLog: logs.ForHTTP(log),
			ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10,
		}
	}
	// Port 80 answers the certificate's challenge and sends browsers on to https. It refuses
	// everything else: a phone deletes a payment that is redirected.
	s := &secure{https: server(handler), http: server(manager.HTTPHandler(nil))}
	s.https.TLSConfig = settings
	if s.onHTTPS, err = net.Listen("tcp", httpsPort); err != nil {
		return nil, fmt.Errorf("could not open port 443 for HTTPS (is another web server using it?): %w", err)
	}
	if s.onHTTP, err = net.Listen("tcp", httpPort); err != nil {
		s.onHTTPS.Close()
		return nil, fmt.Errorf("could not open port 80, which HTTPS needs too (is another web server using it?): %w", err)
	}
	return s, nil
}

// patient waits longer after each failure to get a certificate. Every visitor asks for one, and the
// issuer allows only a few failures an hour. Restarting the server tries again at once.
type patient struct {
	get  func(*tls.ClientHelloInfo) (*tls.Certificate, error)
	host string
	log  *slog.Logger
	now  func() time.Time

	mu       sync.Mutex
	failures int
	until    time.Time
}

var waits = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}

var errWaiting = errors.New("waiting before asking for a certificate again")

func (p *patient) certificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	// The issuer's own check, and strangers who ask for another name, never count.
	if slices.Contains(hello.SupportedProtos, acme.ALPNProto) || !strings.EqualFold(strings.TrimSuffix(hello.ServerName, "."), p.host) {
		return p.get(hello)
	}
	p.mu.Lock()
	waiting := p.now().Before(p.until)
	p.mu.Unlock()
	if waiting {
		return nil, errWaiting
	}
	cert, err := p.get(hello)
	p.mu.Lock()
	defer p.mu.Unlock()
	if err == nil {
		p.failures = 0
		return cert, nil
	}
	// Several visitors can wait for the same try. It counts once.
	if !p.now().Before(p.until) {
		p.until = p.now().Add(waits[min(p.failures, len(waits)-1)])
		p.failures++
		p.log.Error("could not get a certificate for HTTPS", "problem", certificateProblem(err), "error", err)
	}
	return nil, err
}

func certificateProblem(err error) string {
	if denied := (*acme.AuthorizationError)(nil); errors.As(err, &denied) {
		return "the issuer could not reach this server at its address: check the DNS record and ports 80 and 443"
	}
	if answer := (*acme.Error)(nil); errors.As(err, &answer) {
		if _, limited := acme.RateLimit(answer); limited {
			return "the issuer got too many requests for this address: wait an hour"
		}
		return "the issuer refused"
	}
	return "the issuer did not answer"
}
