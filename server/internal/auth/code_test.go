package auth

import (
	"strings"
	"testing"
	"time"
)

// The examples of RFC 6238, appendix B, with the last 6 of their 8 digits.
func TestCodesAreThoseOfTheStandard(t *testing.T) {
	secret := letters.EncodeToString([]byte("12345678901234567890"))
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130"} {
		if got := CodeNow(secret, time.Unix(at, 0)); got != want {
			t.Errorf("at %d: %s, not %s", at, got, want)
		}
	}
}

func TestACodeWorksOnceAndNotForLong(t *testing.T) {
	secret, now := NewCodeSecret(), time.Unix(1_800_000_000, 0)
	typed, step := CodeNow(secret, now), now.Unix()/30
	for name, c := range map[string]struct {
		later time.Duration
		after int64
		want  int64
	}{
		"now":                 {0, 0, step},
		"a slow clock":        {30 * time.Second, 0, step},
		"a fast clock":        {-30 * time.Second, 0, step},
		"too late":            {time.Minute, 0, 0},
		"too early":           {-time.Minute, 0, 0},
		"used":                {0, step, 0},
		"after a used one":    {0, step - 1, step},
		"older than the last": {0, step + 1, 0},
	} {
		if got := CodeStep(secret, typed, c.after, now.Add(c.later)); got != c.want {
			t.Errorf("%s: %d, not %d", name, got, c.want)
		}
	}
	for _, wrong := range []string{"", "12345", typed + "0"} {
		if CodeStep(secret, wrong, 0, now) != 0 {
			t.Errorf("%q works", wrong)
		}
	}
	if CodeStep(NewCodeSecret(), typed, 0, now) != 0 {
		t.Error("someone else's code works")
	}
}

func TestRecoveryCodes(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range NewRecoveryCodes() {
		if len(c) != 9 || c[4] != '-' || seen[c] || strings.ContainsAny(c, "01IO") {
			t.Fatal(c)
		}
		seen[c] = true
		for _, typed := range []string{c, strings.ToLower(c), " " + strings.ReplaceAll(c, "-", "") + "\n", strings.ReplaceAll(c, "-", " – ")} {
			if got, recovery := CleanCode(typed); got != c || !recovery {
				t.Errorf("%q became %q", typed, got)
			}
		}
	}
	if len(seen) != 10 {
		t.Fatal(len(seen))
	}
	if got, recovery := CleanCode(" 123 456 "); got != "123456" || recovery {
		t.Fatal(got, recovery)
	}
}
