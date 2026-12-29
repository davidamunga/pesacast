// Package config reads the server's settings from the environment and checks them at start.
// A setting is added here in the same change as the code that uses it.
package config

import (
	"cmp"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const prefix = "PESACAST_"

// Every setting the server knows, so a misspelled one can be pointed out.
var known = []string{
	"PESACAST_DATABASE_URL",
	"PESACAST_DATA_DIR",
	"PESACAST_LISTEN",
	"PESACAST_PUBLIC_URL",
	"PESACAST_SECRET_KEY_FILE",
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
	if v := strings.TrimSuffix(env["PESACAST_PUBLIC_URL"], "/"); v != "" {
		// The phone app refuses http://. A path would hide /in/ from a proxy that does not remove it.
		u, err := url.Parse(v)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || v != "https://"+u.Host {
			return Config{}, unknown, errors.New("PESACAST_PUBLIC_URL must look like https://pay.example.co.ke")
		}
		c.PublicURL = v
	}
	c.DataDir = cmp.Or(env["PESACAST_DATA_DIR"], "data")
	c.SecretKeyFile = cmp.Or(env["PESACAST_SECRET_KEY_FILE"], filepath.Join(c.DataDir, "secret.key"))
	c.DatabaseURL = env["PESACAST_DATABASE_URL"]
	if u := c.DatabaseURL; u != "" && !strings.HasPrefix(u, "postgres://") && !strings.HasPrefix(u, "postgresql://") {
		return Config{}, unknown, errors.New("PESACAST_DATABASE_URL must start with postgres://, or be left out to use SQLite")
	}
	return c, unknown, nil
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
