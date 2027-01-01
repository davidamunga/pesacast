package message

import (
	"strings"
	"unicode/utf16"
)

// The letters that every phone network can send as one of 160 (GSM 03.38), and those that count twice.
const (
	gsm      = "@£$¥èéùìòÇ\nØø\rÅåΔ_ΦΓΛΩΠΨΣΘΞÆæßÉ !\"#¤%&'()*+,-./0123456789:;<=>?¡ABCDEFGHIJKLMNOPQRSTUVWXYZÄÖÑÜ§¿abcdefghijklmnopqrstuvwxyzäöñüà"
	gsmTwice = "^{}\\[~]|€"
)

// Parts is how many SMS a text is charged as: 160 letters fit in one, or 153 in each of several. One
// letter from outside the networks' alphabet makes that 70 and 67 for the whole text.
func Parts(text string) int {
	size := 0
	for _, c := range text {
		switch {
		case strings.ContainsRune(gsm, c):
			size++
		case strings.ContainsRune(gsmTwice, c):
			size += 2
		default:
			return pages(len(utf16.Encode([]rune(text))), 70, 67)
		}
	}
	return pages(size, 160, 153)
}

// Usual says whether a text has only letters that every phone network can send as one of 160.
func Usual(text string) bool {
	return !strings.ContainsFunc(text, func(c rune) bool { return !strings.ContainsRune(gsm+gsmTwice, c) })
}

func pages(size, one, each int) int {
	if size <= one {
		return 1
	}
	return (size + each - 1) / each
}

// Straight puts plain quotes and dashes in place of the curly ones that phones and computers type by
// themselves. One of those would more than double what an SMS costs.
var Straight = strings.NewReplacer("‘", "'", "’", "'", "“", `"`, "”", `"`, "–", "-", "—", "-", "…", "...", "\u00a0", " ").Replace
