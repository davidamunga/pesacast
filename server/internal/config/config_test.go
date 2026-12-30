package config

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestListensOnlyOnThisComputerByDefault(t *testing.T) {
	c, _, err := Load(nil)
	if err != nil || c.Listen != "127.0.0.1:8080" {
		t.Fatalf("got %q, %v", c.Listen, err)
	}
}

func TestListen(t *testing.T) {
	for v, ok := range map[string]bool{
		":8080": true, "0.0.0.0:80": true, "[::1]:8080": true, " :8080 ": true, "": true,
		"8080": false, "localhost": false, ":http": false, ":70000": false, ":": false,
	} {
		_, _, err := Load([]string{"PESACAST_LISTEN=" + v})
		if (err == nil) != ok {
			t.Errorf("%q: got error %v, want ok=%v", v, err, ok)
		}
	}
}

func TestErrorsDoNotRepeatTheValue(t *testing.T) {
	_, _, err := Load([]string{"PESACAST_LISTEN=hunter2"})
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("got %v", err)
	}
}

func TestNamesUnknownSettings(t *testing.T) {
	_, unknown, err := Load([]string{"PESACAST_LISTN=:1", "HOME=/x", "PESACAST_AAA=1", "PESACAST_LISTEN=:2"})
	if err != nil || !slices.Equal(unknown, []string{"PESACAST_AAA", "PESACAST_LISTN"}) {
		t.Fatalf("got %v, %v", unknown, err)
	}
}

func TestWhereDataIsKept(t *testing.T) {
	c, _, err := Load(nil)
	if err != nil || c.DataDir != "data" || c.SecretKeyFile != "data/secret.key" || c.DatabaseURL != "" {
		t.Fatalf("%+v, %v", c, err)
	}
	c, _, err = Load([]string{"PESACAST_DATA_DIR=/data", "PESACAST_DATABASE_URL=postgres://db/x"})
	if err != nil || c.SecretKeyFile != "/data/secret.key" || c.DatabaseURL != "postgres://db/x" {
		t.Fatalf("%+v, %v", c, err)
	}
	c, _, err = Load([]string{"PESACAST_SECRET_KEY_FILE=/run/secrets/key"})
	if err != nil || c.SecretKeyFile != "/run/secrets/key" {
		t.Fatalf("%+v, %v", c, err)
	}
	if _, _, err = Load([]string{"PESACAST_DATABASE_URL=mysql://u:hunter2@db/x"}); err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Fatal(err)
	}
}

func TestPublicURL(t *testing.T) {
	for v, want := range map[string]string{
		"https://pay.example.co.ke": "https://pay.example.co.ke", "https://pay.example.co.ke/": "https://pay.example.co.ke",
		"https://x:8443": "https://x:8443", "": "",
		"http://x": "bad", "pay.example.co.ke": "bad", "https://": "bad", "https://x/pay": "bad", "https://u:p@x": "bad", "https://x?a": "bad",
	} {
		c, _, err := Load([]string{"PESACAST_PUBLIC_URL=" + v})
		if (err != nil) != (want == "bad") || err == nil && c.PublicURL != want {
			t.Errorf("%q: %q, %v", v, c.PublicURL, err)
		}
	}
}

func TestTrustedProxies(t *testing.T) {
	for value, want := range map[string]string{
		"":                             "[127.0.0.0/8 ::1/128]",
		"10.0.0.1, 172.16.0.0/12, ::2": "[127.0.0.0/8 ::1/128 10.0.0.1/32 172.16.0.0/12 ::2/128]",
		"caddy":                        "bad",
		"0.0.0.0/0":                    "bad",
		"10.0.0.0/33":                  "bad",
	} {
		c, _, err := Load([]string{"PESACAST_TRUSTED_PROXIES=" + value})
		got := fmt.Sprint(c.TrustedProxies)
		if err != nil {
			got = "bad"
		}
		if got != want {
			t.Errorf("%q: %s, not %s", value, got, want)
		}
	}
}

func TestPrivateWebhooksAreOffUnlessAsked(t *testing.T) {
	for value, want := range map[string]bool{"": false, "true": true, "1": true, "false": false} {
		if c, _, err := Load([]string{"PESACAST_ALLOW_PRIVATE_WEBHOOKS=" + value}); err != nil || c.AllowPrivateWebhooks != want {
			t.Error(value, c.AllowPrivateWebhooks, err)
		}
	}
	if _, _, err := Load([]string{"PESACAST_ALLOW_PRIVATE_WEBHOOKS=yes please"}); err == nil {
		t.Error("nonsense was accepted")
	}
}

func TestHTTPSNeedsAName(t *testing.T) {
	for address, ok := range map[string]bool{
		"https://pay.example.co.ke": true, "": false, "https://pay.example.co.ke:8443": false,
		"https://203.0.113.10": false, "https://[2001:db8::1]": false, "https://localhost": false,
	} {
		c, _, err := Load([]string{"PESACAST_HTTPS=true", "PESACAST_PUBLIC_URL=" + address})
		if (err == nil) != ok || c.HTTPS != ok {
			t.Errorf("%q: %v, %v", address, c.HTTPS, err)
		}
	}
	if c, _, err := Load(nil); err != nil || c.HTTPS {
		t.Error("HTTPS is not off by default", err)
	}
	for _, bad := range []string{"PESACAST_HTTPS=sure", "PESACAST_ACME_DIRECTORY=http://x"} {
		if _, _, err := Load([]string{bad}); err == nil {
			t.Error(bad, "was accepted")
		}
	}
}
