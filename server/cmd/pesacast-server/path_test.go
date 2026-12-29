package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/davidamunga/pesacast/server/internal/store"
)

// The test program can also run as the real one, so that it can be killed.
func TestMain(m *testing.M) {
	if os.Getenv("RUN_AS_SERVER") != "" {
		main()
	}
	os.Exit(m.Run())
}

type process struct {
	*exec.Cmd
	address string
}

func command(t *testing.T, dir string, args ...string) *exec.Cmd {
	c := exec.Command(os.Args[0], args...)
	c.Env = append(os.Environ(), "RUN_AS_SERVER=1", "PESACAST_LISTEN=127.0.0.1:0", "PESACAST_DATA_DIR="+dir, "PESACAST_PUBLIC_URL=https://pay.example.co.ke")
	return c
}

func startProcess(t *testing.T, dir string) process {
	t.Helper()
	var log output
	c := command(t, dir, "serve")
	c.Stderr = &log
	return begin(t, c, &log)
}

// begin starts a server that writes its log to log, and waits until it listens.
func begin(t *testing.T, c *exec.Cmd, log *output) process {
	t.Helper()
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Process.Kill() })
	listen, address := regexp.MustCompile(`listen=(\S+)`), ""
	eventually(t, func() bool {
		if m := listen.FindStringSubmatch(log.String()); m != nil {
			address = "http://" + m[1]
		}
		return address != ""
	})
	return process{c, address}
}

func eventually(t *testing.T, done func() bool) {
	t.Helper()
	for range 500 {
		if done() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("did not happen within 5 seconds")
}

var values = regexp.MustCompile(`https://pay\.example\.co\.ke(/in/\S+)\n +Access token +(\S+)\n +Signing secret +(\S+)`)

func addTill(t *testing.T, dir, name string) (path, token, secret string) {
	t.Helper()
	out, err := command(t, dir, "number", "add", "--business", "Test shop", "--name", name, "--phone", "0700000000").CombinedOutput()
	m := values.FindStringSubmatch(string(out))
	if err != nil || m == nil {
		t.Fatalf("%s %v", out, err)
	}
	return m[1], m[2], m[3]
}

// A phone sends each payment until it is told that it was stored. Here the server is killed again
// and again while many arrive. In the end each must be there exactly once.
func TestNoPaymentIsLostOrDoubledWhenTheServerIsKilled(t *testing.T) {
	dir := t.TempDir()
	path, token, secret := addTill(t, dir, "Till A") // before the first start
	server := startProcess(t, dir)
	addTill(t, dir, "Till B") // and while it runs

	var mu sync.Mutex
	address := server.address
	send := func(n int) int {
		mu.Lock()
		to := address + path
		mu.Unlock()
		body := fmt.Sprintf(`{"schema_version":1,"transactions":[{"direction":"received","amount":1,"ref":"EXP%d","time":"2026-12-29T12:00:00+03:00"}]}`, n)
		timestamp := strconv.FormatInt(time.Now().Unix(), 10)
		mac := hmac.New(sha256.New, []byte(secret))
		io.WriteString(mac, timestamp+"."+body)
		r, _ := http.NewRequest("POST", to, bytes.NewBufferString(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("X-PesaCast-Timestamp", timestamp)
		r.Header.Set("X-PesaCast-Signature", "v1="+hex.EncodeToString(mac.Sum(nil)))
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			return 0
		}
		res.Body.Close()
		return res.StatusCode
	}

	const phones, each = 10, 60
	var wg sync.WaitGroup
	var retries int
	for p := range phones {
		wg.Go(func() {
			for i := range each {
				for {
					code := send(p*each + i)
					if code == 200 {
						break
					}
					if code != 0 && code != 503 {
						t.Errorf("the phone would have deleted the payment or stopped: %d", code)
						return
					}
					mu.Lock()
					retries++
					mu.Unlock()
					time.Sleep(20 * time.Millisecond)
				}
				time.Sleep(20 * time.Millisecond)
			}
		})
	}
	for range 4 {
		time.Sleep(300 * time.Millisecond)
		server.Process.Kill()
		server.Wait()
		server = startProcess(t, dir)
		mu.Lock()
		address = server.address
		mu.Unlock()
	}
	wg.Wait()
	server.Process.Kill()
	server.Wait()
	if retries == 0 {
		t.Fatal("the server was never missed, so this tested nothing")
	}

	db, err := store.Open(t.Context(), store.Options{DataDir: dir, KeyFile: filepath.Join(dir, "secret.key")})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	shops, err := db.Businesses(t.Context())
	if err != nil || len(shops) != 1 {
		t.Fatal("both tills belong to one business:", shops, err)
	}
	got, err := db.PaymentsAfter(t.Context(), shops[0].ID, 0, 10_000)
	if err != nil {
		t.Fatal(err)
	}
	refs := map[string]bool{}
	for _, p := range got {
		refs[p.Ref] = true
	}
	if len(got) != phones*each || len(refs) != phones*each {
		t.Fatalf("%d payments, %d different, want %d", len(got), len(refs), phones*each)
	}
}

func TestNumberAddSaysWhatIsMissing(t *testing.T) {
	for _, args := range [][]string{
		{"number", "add", "--name", "Till A"},
		{"number", "add", "--business", "Mama", "Njeri", "--name", "Till A", "--phone", "07"},
		{"number", "add", "--busness", "x"},
	} {
		dir := filepath.Join(t.TempDir(), "data")
		out, err := command(t, dir, args...).CombinedOutput()
		if err == nil || !strings.HasPrefix(string(out), "pesacast-server: ") {
			t.Errorf("%v: %s", args, out)
		}
		if _, err := os.Stat(dir); err == nil {
			t.Errorf("%v: made a database anyway", args)
		}
	}
}

func TestHealthCommand(t *testing.T) {
	server := startProcess(t, t.TempDir())
	check := command(t, t.TempDir(), "health")
	check.Env = append(check.Env, "PESACAST_LISTEN="+strings.TrimPrefix(server.address, "http://"))
	if out, err := check.CombinedOutput(); err != nil {
		t.Fatal(string(out), err)
	}
	server.Process.Kill()
	server.Wait()
	check = command(t, t.TempDir(), "health")
	check.Env = append(check.Env, "PESACAST_LISTEN="+strings.TrimPrefix(server.address, "http://"))
	if out, err := check.CombinedOutput(); err == nil {
		t.Fatal(string(out))
	}
}
