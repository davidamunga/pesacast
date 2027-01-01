package store

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestProvidersAreKeptSealed(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		_, err := s.Provider(t.Context(), SMS, noon)
		wantNotFound(t, err)
		must(t, s.SetProvider(t.Context(), Provider{Kind: SMS, Adapter: "http", Settings: []byte(`{"key":"s3cret"}`), Limit: 50}, noon))
		p, err := s.Provider(t.Context(), SMS, noon)
		if must(t, err); string(p.Settings) != `{"key":"s3cret"}` || p.Adapter != "http" || p.Limit != 50 || !p.Tested.Equal(noon) || p.Paused != "" {
			t.Fatal(p)
		}
		var sealed string
		must(t, s.queryRow(t.Context(), `SELECT sealed_settings FROM providers`).Scan(&sealed))
		if strings.Contains(sealed, "s3cret") {
			t.Fatal("the key can be read in the database")
		}
		_, err = s.Provider(t.Context(), Email, noon)
		wantNotFound(t, err)

		must(t, s.TestedProvider(t.Context(), SMS, "sign_in", 401, noon.Add(time.Hour)))
		if p, err = s.Provider(t.Context(), SMS, noon); err != nil || p.Problem != "sign_in" || p.Status != 401 {
			t.Fatal(p, err)
		}
		must(t, s.SetProvider(t.Context(), Provider{Kind: SMS, Adapter: "http", Settings: []byte(`{}`), Limit: 9}, noon))
		if p, err = s.Provider(t.Context(), SMS, noon); err != nil || p.Problem != "" || p.Status != 0 || p.Limit != 9 {
			t.Fatal(p, err)
		}
		must(t, s.RemoveProvider(t.Context(), SMS))
		wantNotFound(t, s.RemoveProvider(t.Context(), SMS))
		wantNotFound(t, s.SetSMSLimit(t.Context(), 5))
		wantNotFound(t, s.TestedProvider(t.Context(), SMS, "", 200, noon))
	})
}

func TestManyMessagesAtOnceStayWithinTheLimit(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		must(t, s.SetProvider(t.Context(), Provider{Kind: SMS, Settings: []byte(`{}`), Limit: 5}, noon))
		var went atomic.Int32
		var all sync.WaitGroup
		for range 20 {
			all.Go(func() {
				switch err := s.CountMessage(t.Context(), SMS, 1, 5, noon); {
				case err == nil:
					went.Add(1)
				case !errors.Is(err, ErrLimit):
					t.Error(err)
				}
			})
		}
		all.Wait()
		if went.Load() != 5 {
			t.Fatal(went.Load())
		}
		must(t, s.UncountMessage(t.Context(), SMS, 1, noon))
		must(t, s.CountMessage(t.Context(), SMS, 1, 5, noon))
		if err := s.CountMessage(t.Context(), SMS, 1, 5, noon); !errors.Is(err, ErrLimit) {
			t.Fatal(err)
		}
		must(t, s.CountMessage(t.Context(), Email, 1, 0, noon))
		must(t, s.CountMessage(t.Context(), SMS, 1, 5, noon.Add(24*time.Hour)))
		if p, err := s.Provider(t.Context(), SMS, noon.Add(24*time.Hour)); err != nil || p.Sent != 1 {
			t.Fatal(p, err)
		}
	})
}

// A copy beside the real server must not send anything by itself.
func TestRestoredProvidersWait(t *testing.T) {
	for _, lost := range []bool{false, true} {
		o := options(t)
		s := open(t, o)
		newShop(t, s)
		must(t, s.SetProvider(t.Context(), Provider{Kind: Email, Adapter: "smtp", Settings: []byte(`{"password":"s3cret"}`)}, noon))
		b, err := s.Backup(t.Context(), noon)
		must(t, err)
		must(t, s.Close())
		_, err = Restore(t.Context(), o, RestoreOptions{From: b.Name, NewKey: lost}, noon)
		must(t, err)
		s = open(t, o)
		p, err := s.Provider(t.Context(), Email, noon)
		if lost {
			wantNotFound(t, err) // nobody can read its password any more
			continue
		}
		if must(t, err); p.Paused != PausedRestored || string(p.Settings) != `{"password":"s3cret"}` {
			t.Fatal(p)
		}
		must(t, s.TestedProvider(t.Context(), Email, "refused", 550, noon))
		if p, err = s.Provider(t.Context(), Email, noon); err != nil || p.Paused == "" {
			t.Fatal("a failed test started it", err)
		}
		must(t, s.TestedProvider(t.Context(), Email, "", 250, noon))
		if p, err = s.Provider(t.Context(), Email, noon); err != nil || p.Paused != "" {
			t.Fatal(p, err)
		}
	}
}
