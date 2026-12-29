// Package config reads the server's settings from the environment and checks them at start.
// A setting is added here in the same change as the code that uses it.
package config

import (
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
)

const prefix = "PESACAST_"

// Every setting the server knows, so a misspelled one can be pointed out.
var known = []string{"PESACAST_LISTEN"}

type Config struct {
	// Listen is the address to accept connections on. The default is this computer only: the
	// server speaks plain HTTP and expects a proxy that adds HTTPS in front of it.
	Listen string
}

// Load reads settings from environ (the form of os.Environ). The second result names settings that
// start with PESACAST_ but mean nothing to this version. Errors never repeat a setting's value,
// because later settings hold passwords.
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
