// Package config reads the server's settings from the environment and checks them at start.
// A setting is added here in the same change as the code that uses it.
package config

import (
	"cmp"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const prefix = "PESACAST_"

// Every setting the server knows, so a misspelled one can be pointed out.
var known = []string{
	"PESACAST_ACME_DIRECTORY",
	"PESACAST_ALLOW_PRIVATE_WEBHOOKS",
	"PESACAST_DATABASE_URL",
	"PESACAST_DATA_DIR",
	"PESACAST_HTTPS",
	"PESACAST_LISTEN",
	"PESACAST_PUBLIC_URL",
	"PESACAST_SECRET_KEY_FILE",
	"PESACAST_TRUSTED_PROXIES",
}

type Config struct {
	// Listen is the address to accept connections on. The default is this computer only: the
	// server speaks plain HTTP and expects a proxy that adds HTTPS in front of it.
	Listen string
	// PublicURL is where phones reach the server, like https://pay.example.co.ke, or empty.
	PublicURL string
	// DataDir holds the SQLite database, the key file and the lock.
	DataDir string
	// DatabaseURL is a postgres:// address, or empty for SQLite in DataDir.
	DatabaseURL string
	// SecretKeyFile encrypts what the server must be able to read back. Kept apart from the database.
	SecretKeyFile string
	// TrustedProxies may say where a request came from. This computer always may.
	TrustedProxies []netip.Prefix
	// AllowPrivateWebhooks lets webhooks go to this computer and its network, and there without HTTPS.
	AllowPrivateWebhooks bool
	// HTTPS also serves PublicURL on ports 443 and 80, with a certificate the server gets by itself.
	HTTPS bool
	// ACMEDirectory is where it gets the certificate, or empty for Let's Encrypt.
	ACMEDirectory string
}

// Load reads settings from environ (the form of os.Environ). The second result names settings that
// start with PESACAST_ but mean nothing to this version. Errors never repeat a setting's value,
// because some hold passwords.
func Load(environ []string) (Config, []string, error) {
	env := map[string]string{}
	var unknown []string
	for _, kv := range environ {
		name, value, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		if !slices.Contains(known, name) {
			unknown = append(unknown, name)
			continue
		}
		env[name] = strings.TrimSpace(value)
	}
	slices.Sort(unknown)

	c := Config{Listen: "127.0.0.1:8080"}
	if v := env["PESACAST_LISTEN"]; v != "" {
		if err := checkListen(v); err != nil {
			return Config{}, unknown, err
		}
		c.Listen = v
	}
	var err error
	if c.PublicURL, err = PublicURL(env["PESACAST_PUBLIC_URL"]); err != nil {
		return Config{}, unknown, fmt.Errorf("PESACAST_PUBLIC_URL %w", err)
	}
	c.DataDir = cmp.Or(env["PESACAST_DATA_DIR"], "data")
	c.SecretKeyFile = cmp.Or(env["PESACAST_SECRET_KEY_FILE"], filepath.Join(c.DataDir, "secret.key"))
	c.DatabaseURL = env["PESACAST_DATABASE_URL"]
	if u := c.DatabaseURL; u != "" && !strings.HasPrefix(u, "postgres://") && !strings.HasPrefix(u, "postgresql://") {
		return Config{}, unknown, errors.New("PESACAST_DATABASE_URL must start with postgres://, or be left out to use SQLite")
	}
	c.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")}
	for v := range strings.SplitSeq(env["PESACAST_TRUSTED_PROXIES"], ",") {
		if v = strings.TrimSpace(v); v == "" {
			continue
		}
		p, err := netip.ParsePrefix(v)
		if ip, notOne := netip.ParseAddr(v); notOne == nil {
			p, err = ip.Prefix(ip.BitLen())
		}
		// Trusting everyone would let anyone claim any address.
		if err != nil || p.Bits() == 0 {
			return Config{}, unknown, errors.New("PESACAST_TRUSTED_PROXIES must be addresses or ranges with commas between, like 172.16.0.0/12")
		}
		c.TrustedProxies = append(c.TrustedProxies, p)
	}
	if v := env["PESACAST_ALLOW_PRIVATE_WEBHOOKS"]; v != "" {
		if c.AllowPrivateWebhooks, err = strconv.ParseBool(v); err != nil {
			return Config{}, unknown, errors.New("PESACAST_ALLOW_PRIVATE_WEBHOOKS must be true or false")
		}
	}
	if v := env["PESACAST_HTTPS"]; v != "" {
		if c.HTTPS, err = strconv.ParseBool(v); err != nil {
			return Config{}, unknown, errors.New("PESACAST_HTTPS must be true or false")
		}
	}
	if c.HTTPS && !canHaveCertificate(c.PublicURL) {
		return Config{}, unknown, errors.New("PESACAST_HTTPS needs PESACAST_PUBLIC_URL with a domain name and no port, like https://pay.example.co.ke")
	}
	if c.ACMEDirectory = env["PESACAST_ACME_DIRECTORY"]; c.ACMEDirectory != "" && !strings.HasPrefix(c.ACMEDirectory, "https://") {
		return Config{}, unknown, errors.New("PESACAST_ACME_DIRECTORY must start with https://")
	}
	return c, unknown, nil
}

// PublicURL checks an address where phones reach the server, and tidies it. Empty stays empty.
func PublicURL(v string) (string, error) {
	if v = strings.TrimSuffix(strings.TrimSpace(v), "/"); v == "" {
		return "", nil
	}
	// The phone app refuses http://. A path would hide /in/ from a proxy that does not remove it.
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || v != "https://"+u.Host {
		return "", errors.New("must look like https://pay.example.co.ke")
	}
	return v, nil
}

func canHaveCertificate(publicURL string) bool {
	u, err := url.Parse(publicURL)
	if err != nil || u.Port() != "" || !strings.Contains(u.Hostname(), ".") {
		return false
	}
	_, notIP := netip.ParseAddr(u.Hostname())
	return notIP != nil
}

func checkListen(v string) error {
	_, port, err := net.SplitHostPort(v)
	if err == nil {
		_, err = strconv.ParseUint(port, 10, 16)
	}
	if err != nil {
		return fmt.Errorf("PESACAST_LISTEN must be an address and a port, like 127.0.0.1:8080 or :8080")
	}
	return nil
}
