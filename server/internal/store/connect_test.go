package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConnectCodes(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		ctx := t.Context()
		use := func(code, claim string, at time.Time, d NewSender) {
			t.Helper()
			_, got, err := s.UseConnectCode(ctx, code, claim, at)
			must(t, err)
			if got != d {
				t.Fatal("not the token and secret of the sender")
			}
		}
		refused := func(code, claim string, at time.Time) {
			t.Helper()
			number, got, err := s.UseConnectCode(ctx, code, claim, at)
			wantNotFound(t, err)
			if number != "" || got != (NewSender{}) {
				t.Fatal("a refusal gave something away")
			}
		}
		h := newShop(t, s)
		code, err := s.NewConnectCode(ctx, h.business, h.sender, noon)
		must(t, err)
		if len(code) < 20 {
			t.Fatal("a code that can be guessed")
		}
		refused("none", "phone", noon)
		refused(code, "phone", noon.Add(ConnectLasts))
		use(code, "phone", noon, h.sender)
		use(code, "phone", noon.Add(time.Minute), h.sender) // it lost the first answer
		refused(code, "someone else", noon)
		refused(code, "", noon)
		must(t, s.Heard(ctx, h.business, h.sender.ID, noon, true))
		refused(code, "phone", noon) // it has what it needs

		// A newer code, or removing the number, ends one that nobody used.
		first, err := s.ReplaceSender(ctx, h.business, h.number)
		must(t, err)
		old, err := s.NewConnectCode(ctx, h.business, first, noon)
		must(t, err)
		next, err := s.ReplaceSender(ctx, h.business, h.number)
		must(t, err)
		newer, err := s.NewConnectCode(ctx, h.business, next, noon)
		must(t, err)
		refused(old, "phone", noon)
		if _, err := s.NewConnectCode(ctx, h.business, first, noon); err == nil {
			t.Fatal("a code for a sender that was stopped")
		}
		must(t, s.RemoveNumber(ctx, h.business, h.number))
		refused(newer, "phone", noon)

		count := func() (n int) {
			must(t, s.queryRow(ctx, `SELECT COUNT(*) FROM connect_codes`).Scan(&n))
			return n
		}
		must(t, s.DeleteEnded(ctx, noon.Add(ConnectLasts-time.Second)))
		if count() != 3 {
			t.Fatal("codes were deleted too early")
		}
		must(t, s.DeleteEnded(ctx, noon.Add(ConnectLasts)))
		if count() != 0 {
			t.Fatal("a token was kept after its code ended")
		}
	})
}

func TestTwoPhonesWithOneCode(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		code, err := s.NewConnectCode(t.Context(), h.business, h.sender, noon)
		must(t, err)
		won := make(chan bool)
		for _, claim := range []string{"a", "b", "c", "d"} {
			go func() {
				_, _, err := s.UseConnectCode(t.Context(), code, claim, noon)
				won <- err == nil
			}()
		}
		n := 0
		for range 4 {
			if <-won {
				n++
			}
		}
		if n != 1 {
			t.Fatal(n, "phones got the credentials")
		}
	})
}

func TestBackupsHoldNoSetupLinks(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		_, err := s.NewConnectCode(t.Context(), h.business, h.sender, noon)
		must(t, err)
		var sealed string
		must(t, s.queryRow(t.Context(), `SELECT sealed_token FROM connect_codes`).Scan(&sealed))
		b, err := s.Backup(t.Context(), noon)
		must(t, err)
		file, err := os.ReadFile(filepath.Join(o.DataDir, backupsFolder, b.Name))
		must(t, err)
		if sealed == "" || strings.Contains(string(file), sealed) {
			t.Fatal("the token of a phone is in the backup")
		}
		var n int
		must(t, s.queryRow(t.Context(), `SELECT COUNT(*) FROM connect_codes`).Scan(&n))
		if n != 1 {
			t.Fatal("a backup ended a link that someone is about to use")
		}
	})
}
