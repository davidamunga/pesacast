package secret

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func create(t *testing.T) (*Key, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "secret.key")
	k, err := Create(p)
	if err != nil {
		t.Fatal(err)
	}
	return k, p
}

func TestOpensWhatItSealedAfterARestart(t *testing.T) {
	k, p := create(t)
	sealed := k.Seal("sender:1", "s3cret")
	if strings.Contains(sealed, "s3cret") || sealed == k.Seal("sender:1", "s3cret") {
		t.Fatal("should be encrypted, and different each time:", sealed)
	}
	again, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := again.Open("sender:1", sealed); err != nil || got != "s3cret" {
		t.Fatal(got, err)
	}
}

func TestRefusesTheWrongKeyPlaceOrText(t *testing.T) {
	k, _ := create(t)
	other, _ := create(t)
	sealed := k.Seal("sender:1", "s3cret")
	for name, open := range map[string]func() (string, error){
		"another key":   func() (string, error) { return other.Open("sender:1", sealed) },
		"another place": func() (string, error) { return k.Open("sender:2", sealed) },
		"cut short":     func() (string, error) { return k.Open("sender:1", sealed[:12]) },
		"empty":         func() (string, error) { return k.Open("sender:1", "") },
		"not sealed":    func() (string, error) { return k.Open("sender:1", "s3cret") },
	} {
		if got, err := open(); !errors.Is(err, ErrWrongKey) || got != "" {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

func TestKeyFile(t *testing.T) {
	_, p := create(t)
	info, err := os.Stat(p)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal(info.Mode(), err)
	}
	before, _ := os.ReadFile(p)
	if _, err := Create(p); !errors.Is(err, fs.ErrExist) {
		t.Fatal("must not replace a key, got", err)
	}
	if after, _ := os.ReadFile(p); string(after) != string(before) {
		t.Fatal("the key changed")
	}
	if left, _ := os.ReadDir(filepath.Dir(p)); len(left) != 1 {
		t.Fatal("left files behind:", left)
	}
	if _, err := Load(p + "x"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	os.WriteFile(p+"y", []byte("hunter2"), 0o600)
	if _, err := Load(p + "y"); err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Fatal(err)
	}
}
