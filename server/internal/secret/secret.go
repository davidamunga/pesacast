// Package secret encrypts the few values the server must be able to read back, such as signing
// secrets. The key is a file kept outside the database, so a stolen database alone reveals none.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	keySize = 32
	version = "v1:" // so the method can change later
)

// ErrWrongKey also covers a value that was damaged, or moved from the place it was sealed for.
var ErrWrongKey = errors.New("the value cannot be decrypted with this key")

type Key struct{ aead cipher.AEAD }

// Load reads the key file. If there is none the error matches fs.ErrNotExist.
func Load(path string) (*Key, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(raw) != keySize {
		return nil, fmt.Errorf("%s is not a PesaCast key file", path)
	}
	return newKey(raw)
}

// Create makes a new key file, and never replaces one. It returns only once the file is safely on
// disk, because losing it later would make everything sealed with it unreadable.
func Create(path string) (*Key, error) {
	raw := make([]byte, keySize)
	rand.Read(raw)
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".secret.key-") // readable by its owner only
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(base64.StdEncoding.EncodeToString(raw) + "\n")
	if err = errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return nil, err
	}
	// Unlike a rename, a link fails if the name is taken.
	if err := os.Link(tmp.Name(), path); err != nil {
		return nil, err
	}
	d, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer d.Close()
	if err := d.Sync(); err != nil && !errors.Is(err, fs.ErrInvalid) {
		return nil, err
	}
	return newKey(raw)
}

func newKey(raw []byte) (*Key, error) {
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &Key{aead}, nil
}

// Seal encrypts text for one place, such as "sender:snd_1". It can only be opened for that place, so
// swapping two rows in the database does not swap their secrets.
func (k *Key) Seal(place, text string) string {
	return version + base64.StdEncoding.EncodeToString(k.aead.Seal(nil, nil, []byte(text), []byte(place)))
}

func (k *Key) Open(place, sealed string) (string, error) {
	body, ok := strings.CutPrefix(sealed, version)
	b, err := base64.StdEncoding.DecodeString(body)
	if !ok || err != nil {
		return "", ErrWrongKey
	}
	text, err := k.aead.Open(nil, nil, b, []byte(place))
	if err != nil {
		return "", ErrWrongKey
	}
	return string(text), nil
}

// Sign makes the signature that phones put on what they send here, and that this server puts on what
// it sends on (docs/webhooks.md).
func Sign(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	io.WriteString(mac, timestamp+".")
	mac.Write(body)
	return "v1=" + hex.EncodeToString(mac.Sum(nil))
}
