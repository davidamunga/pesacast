package message

import (
	"strings"
	"testing"
)

func TestHowManySMSATextIs(t *testing.T) {
	for text, want := range map[string]int{
		"":                                       1,
		strings.Repeat("a", 160):                 1,
		strings.Repeat("a", 161):                 2,
		strings.Repeat("a", 306):                 2,
		strings.Repeat("a", 307):                 3,
		strings.Repeat("€", 80):                  1,
		strings.Repeat("€", 81):                  2,
		strings.Repeat("’", 70):                  1,
		strings.Repeat("’", 71):                  2,
		strings.Repeat("🎉", 35):                  1, // two each
		strings.Repeat("🎉", 36):                  2,
		Straight("’" + strings.Repeat("a", 159)): 1,
	} {
		if got := Parts(text); got != want {
			t.Errorf("%d letters, %.9q: %d, want %d", len([]rune(text)), text, got, want)
		}
	}
}
