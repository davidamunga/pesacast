package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The way a shop would do it: a nightly backup and the key go to another computer, and are put back.
func TestBackupAndRestoreFromTheCommandLine(t *testing.T) {
	dir := t.TempDir()
	path, token, _ := addTill(t, dir, "Till A")
	server := startProcess(t, dir)
	send := func(address, ref string) (int, string) {
		return postAs(t, address+path, token, `{"schema_version":1,"transactions":[{"direction":"received","amount":1,"ref":"`+ref+`","time":"2026-12-29T12:00:00+03:00"}]}`)
	}
	eventually(t, func() bool { // made by itself
		all, _ := filepath.Glob(filepath.Join(dir, "backups", "pesacast-*.db"))
		return len(all) == 1
	})
	if status, body := send(server.address, "SAVED"); status != 200 {
		t.Fatal(status, body)
	}
	ask := func(ok bool, dir string, args ...string) string {
		t.Helper()
		b, err := command(t, dir, args...).CombinedOutput()
		if (err == nil) != ok {
			t.Fatalf("%v: %s", args, b)
		}
		return string(b)
	}
	file := regexp.MustCompile(`\S+\.db`).FindString(ask(true, dir, "backup"))
	if file == "" {
		t.Fatal("does not say where the backup is")
	}
	if out := ask(false, dir, "restore", file); !strings.Contains(out, "Stop it first") {
		t.Fatal(out)
	}
	server.Process.Kill()
	server.Wait()

	other := filepath.Join(t.TempDir(), "data")
	if out := ask(false, other, "restore", file); !strings.Contains(out, "--new-key") {
		t.Fatal(out)
	}
	out := ask(true, other, "restore", file, "--key", filepath.Join(dir, "secret.key"))
	if !strings.Contains(out, "Start the server again") || strings.Contains(out, "before-restore") {
		t.Fatal(out)
	}
	moved := startProcess(t, other)
	if status, body := send(moved.address, "NEXT"); status != 200 {
		t.Fatal("the phone does not work with the restored server:", status, body)
	}
	moved.Process.Kill()
	moved.Wait()

	if out := ask(true, other, "restore", "--new-key", file); !strings.Contains(out, "no phone is connected") || !strings.Contains(out, "before-restore") {
		t.Fatal(out)
	}
	moved = startProcess(t, other)
	if status, _ := send(moved.address, "NEXT"); status != 401 {
		t.Fatal("the phone must keep its payments until it is connected again:", status)
	}
}

func TestRestoreSaysWhatIsMissing(t *testing.T) {
	for _, args := range [][]string{{"restore"}, {"restore", "a", "b"}, {"restore", "a", "--nope"}, {"restore", "a", "--key", "k", "--new-key"}, {"restore", "none.db"}} {
		dir := filepath.Join(t.TempDir(), "data")
		out, err := command(t, dir, args...).CombinedOutput()
		if err == nil || !strings.HasPrefix(string(out), "pesacast-server: ") {
			t.Errorf("%v: %s", args, out)
		}
		if _, err := os.Stat(filepath.Join(dir, "pesacast.db")); err == nil {
			t.Errorf("%v: made a database", args)
		}
	}
}
