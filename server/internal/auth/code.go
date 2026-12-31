package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Codes from an authenticator app (RFC 6238): 6 digits that change every 30 seconds. Every app knows
// this kind, and some know no other.
const codeLasts = 30

var letters = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewCodeSecret returns what an app needs to make the codes, in the letters that people can type.
func NewCodeSecret() string {
	b := make([]byte, 20)
	rand.Read(b)
	return letters.EncodeToString(b)
}

// CodeAddress is what the picture holds that an app scans.
func CodeAddress(secret, email string) string {
	return "otpauth://totp/" + url.PathEscape("PesaCast:"+email) + "?issuer=PesaCast&secret=" + secret
}

func code(secret []byte, step int64) string {
	mac := hmac.New(sha1.New, secret)
	binary.Write(mac, binary.BigEndian, step)
	sum := mac.Sum(nil)
	at := sum[len(sum)-1] & 15
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[at:])&0x7fffffff%1_000_000)
}

// CodeNow is the code that an app shows.
func CodeNow(secret string, now time.Time) string {
	b, err := letters.DecodeString(secret)
	if err != nil {
		return ""
	}
	return code(b, now.Unix()/codeLasts)
}

// CodeStep says which step a code is from, or 0 if it does not work. It must be later than after,
// which is the step of the last one that was used. A clock may be half a minute off.
func CodeStep(secret, typed string, after int64, now time.Time) (step int64) {
	b, err := letters.DecodeString(secret)
	if err != nil {
		return 0
	}
	this := now.Unix() / codeLasts
	for s := this - 1; s <= this+1; s++ {
		if subtle.ConstantTimeCompare([]byte(code(b, s)), []byte(typed)) == 1 && s > after {
			step = s
		}
	}
	return step
}

// Without letters and digits that look alike. There are 32, so no letter is likelier than another.
const recoveryLetters = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

const recoveryLength = 8

// NewRecoveryCodes returns codes to write down, each for one use when the phone is lost.
func NewRecoveryCodes() []string {
	out := make([]string, 10)
	for i := range out {
		b := make([]byte, recoveryLength)
		rand.Read(b)
		for j := range b {
			b[j] = recoveryLetters[b[j]%32]
		}
		out[i] = string(b[:4]) + "-" + string(b[4:])
	}
	return out
}

// CleanCode takes away what people add when they type a code. It says whether it can be a recovery
// code, which then looks as it did when it was made.
func CleanCode(typed string) (clean string, recovery bool) {
	clean = strings.ToUpper(strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return -1
	}, typed))
	if len(clean) == recoveryLength {
		return clean[:4] + "-" + clean[4:], true
	}
	return clean, false
}
