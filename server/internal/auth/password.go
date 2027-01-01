// Package auth checks passwords and slows down guessing.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"
)

// RFC 9106's choice for a server with little memory, but on one core instead of four, so that
// signing in never takes the whole computer from incoming payments.
const (
	passes  = 3
	threads = 1
	keyLen  = 32
)

// Memory is how many KiB a new hash needs. Only tests of other packages change it, to be quick.
var Memory uint32 = 64 << 10

// ErrBusy means too many people are signing in at this moment.
var ErrBusy = errors.New("too many passwords are being checked")

// Each check needs 64 MB, so they take turns, and a flood is turned away.
var (
	turn  = make(chan struct{}, 1)
	queue = make(chan struct{}, 20)
)

func derive(ctx context.Context, password string, salt []byte, passes, memory uint32, threads uint8) ([]byte, error) {
	select {
	case queue <- struct{}{}:
		defer func() { <-queue }()
	default:
		return nil, ErrBusy
	}
	select {
	case turn <- struct{}{}:
		defer func() { <-turn }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	// The same letter with an accent can be typed as different bytes on different devices.
	return argon2.IDKey([]byte(norm.NFKC.String(password)), salt, passes, memory, threads, keyLen), nil
}

// Hash returns text to store. It holds its own settings, so they can change later.
func Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, 16)
	rand.Read(salt)
	key, err := derive(ctx, password, salt, passes, Memory, threads)
	if err != nil {
		return "", err
	}
	b64 := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, Memory, passes, threads, b64(salt), b64(key)), nil
}

// Matches checks a password against a stored hash. For someone who does not exist, pass "": it takes
// as long and is false, so the time does not tell who has an account.
func Matches(ctx context.Context, password, hash string) (bool, error) {
	if hash == "" {
		_, err := derive(ctx, password, make([]byte, 16), passes, Memory, threads)
		return false, err
	}
	var v int
	var m, t uint32
	var p uint8
	part := strings.Split(hash, "$")
	if len(part) != 6 || part[1] != "argon2id" {
		return false, errors.New("a stored password hash is damaged")
	}
	_, err1 := fmt.Sscanf(part[2]+" "+part[3], "v=%d m=%d,t=%d,p=%d", &v, &m, &t, &p)
	salt, err2 := base64.RawStdEncoding.DecodeString(part[4])
	want, err3 := base64.RawStdEncoding.DecodeString(part[5])
	if errors.Join(err1, err2, err3) != nil || v != argon2.Version || t == 0 || p == 0 || len(want) != keyLen {
		return false, errors.New("a stored password hash is damaged")
	}
	got, err := derive(ctx, password, salt, t, m, p)
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1, err
}

const MinPassword = 12

// What people reach for when told to use 12 characters: these words with numbers around them.
var easy = []string{"", "password", "mypassword", "passw", "qwerty", "qwertyuiop", "qwertyuiopasdf", "asdfghjkl", "abc", "abcd",
	"abcdef", "abcdefgh", "abcdefghijkl", "admin", "administrator", "welcome", "letmein", "iloveyou", "changeme", "pesacast", "mpesa", "safaricom", "nairobi", "kenya"}

// Weak returns why a new password is refused, or "". The email is the account's.
func Weak(password, email string) string {
	if utf8.RuneCountInString(password) < MinPassword {
		return fmt.Sprintf("Use at least %d characters.", MinPassword)
	}
	seen := map[rune]bool{}
	letters := strings.Map(func(r rune) rune {
		seen[r] = true
		if unicode.IsLetter(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, password)
	name, _, _ := strings.Cut(email, "@")
	if len(seen) < 5 || slices.Contains(easy, letters) || strings.EqualFold(password, email) || strings.EqualFold(letters, name) {
		return "This is easy to guess. Try three or four words that do not belong together."
	}
	return ""
}
