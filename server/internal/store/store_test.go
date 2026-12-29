package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Every test here runs on SQLite, and on Postgres too when PESACAST_TEST_POSTGRES_URL is set.
// CI sets it. On your own computer, `pnpm test:postgres` starts a temporary one.
func onEach(t *testing.T, test func(t *testing.T, o Options)) {
	t.Run("sqlite", func(t *testing.T) {
		t.Parallel()
		test(t, options(t))
	})
	t.Run("postgres", func(t *testing.T) {
		admin := os.Getenv("PESACAST_TEST_POSTGRES_URL")
		if admin == "" {
			if os.Getenv("CI") != "" {
				t.Fatal("CI must test on Postgres: set PESACAST_TEST_POSTGRES_URL")
			}
			t.Skip("set PESACAST_TEST_POSTGRES_URL, or run pnpm test:postgres")
		}
		t.Parallel()
		o := options(t)
		o.DatabaseURL = newDatabase(t, admin)
		test(t, o)
	})
}

func options(t *testing.T) Options {
	dir := t.TempDir()
	return Options{DataDir: dir, KeyFile: filepath.Join(dir, "secret.key")}
}

func newDatabase(t *testing.T, admin string) string {
	db, err := sql.Open("pgx", admin)
	must(t, err)
	name := "pesacast_test_" + strings.ToLower(rand.Text())
	_, err = db.Exec(`CREATE DATABASE ` + name)
	must(t, err)
	t.Cleanup(func() {
		db.Exec(`DROP DATABASE ` + name + ` WITH (FORCE)`)
		db.Close()
	})
	u, err := url.Parse(admin)
	must(t, err)
	u.Path = "/" + name
	return u.String()
}

func open(t *testing.T, o Options) *Store {
	t.Helper()
	s, err := Open(t.Context(), o)
	must(t, err)
	t.Cleanup(func() { s.Close() })
	return s
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type shop struct {
	business BusinessID
	number   string
	sender   NewSender
}

func newShop(t *testing.T, s *Store) shop {
	t.Helper()
	b, err := s.CreateBusiness(t.Context(), "Test shop")
	must(t, err)
	n, err := s.AddNumber(t.Context(), b.ID, "Till", "0700000000")
	must(t, err)
	d, err := s.AddSender(t.Context(), b.ID, n.ID)
	must(t, err)
	return shop{b.ID, n.ID, d}
}

var noon = time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)

func payment(ref string) Payment {
	balance := int64(100_050)
	return Payment{Ref: ref, Time: noon, Direction: "received", Type: "mpesa_txn", Currency: "KES", Amount: 50_000, Party: "TEST SENDER", Balance: &balance}
}

func record(t *testing.T, s *Store, h shop, p ...Payment) []Recorded {
	t.Helper()
	r, err := s.Record(t.Context(), h.business, Event{SenderID: h.sender.ID, At: noon, Body: []byte("{}"), Payments: p})
	must(t, err)
	return r
}

func all(t *testing.T, s *Store, b BusinessID) []StoredPayment {
	t.Helper()
	p, err := s.PaymentsAfter(t.Context(), b, 0, 10_000)
	must(t, err)
	return p
}

func count(t *testing.T, s *Store, table string) (n int) {
	t.Helper()
	must(t, s.queryRow(t.Context(), `SELECT count(*) FROM `+table).Scan(&n))
	return n
}

func TestStoresAPaymentOnce(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		first := record(t, s, h, payment("EXP1"))[0]
		again := record(t, s, h, payment("EXP1"))[0]
		if !first.New || again.New || first.ID != again.ID {
			t.Fatal(first, again)
		}
		got := all(t, s, h.business)
		if len(got) != 1 || got[0].ID != first.ID || got[0].NumberID != h.number || !reflect.DeepEqual(got[0].Payment, payment("EXP1")) {
			t.Fatalf("%+v", got)
		}
		if n := count(t, s, "raw_events"); n != 2 {
			t.Fatal("both messages should be kept, got", n)
		}

		// The desktop app reporting the same payment for the same number.
		desktop := h
		var err error
		desktop.sender, err = s.AddSender(t.Context(), h.business, h.number)
		must(t, err)
		if record(t, s, desktop, payment("EXP1"))[0].New {
			t.Fatal("stored twice")
		}
		if n := count(t, s, "payment_sources"); n != 2 {
			t.Fatal("both senders should be noted, got", n)
		}
	})
}

func TestATransferBetweenTwoOfYourNumbersIsTwoPayments(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		out := payment("EXP1")
		out.Direction = "sent"
		record(t, s, h, out)
		record(t, s, h, payment("EXP1"))
		if n := len(all(t, s, h.business)); n != 2 {
			t.Fatal(n)
		}
	})
}

func TestSeqHasNoGapsAndNothingIsLostWhenManySendAtOnce(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		other := newShop(t, s)
		var wg sync.WaitGroup
		for i := range 200 {
			wg.Go(func() {
				// Each payment is sent twice, at the same moment.
				p := payment("EXP" + string(rune('A'+i/2%26)) + string(rune('A'+i/2/26)))
				if _, err := s.Record(t.Context(), h.business, Event{SenderID: h.sender.ID, At: noon, Payments: []Payment{p}}); err != nil {
					t.Error(err)
				}
			})
			wg.Go(func() {
				// Refused ones in the same commits must not disturb the rest.
				if _, err := s.Record(t.Context(), other.business, Event{SenderID: h.sender.ID, At: noon, Payments: []Payment{payment("X")}}); !errors.Is(err, ErrNotFound) {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		got := all(t, s, h.business)
		if len(got) != 100 {
			t.Fatal(len(got))
		}
		for i, p := range got {
			if p.Seq != int64(i+1) {
				t.Fatalf("payment %d has seq %d", i+1, p.Seq)
			}
		}
	})
}

func TestARequestIsStoredWholeOrNotAtAll(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		err := s.write(t.Context(), func(x tx) error {
			if _, err := x.recordPayment(h.business, h.number, payment("EXP1")); err != nil {
				return err
			}
			return x.exec(`INSERT INTO numbers (id) VALUES ('broken')`)
		})
		if err == nil {
			t.Fatal("should fail")
		}
		if n := len(all(t, s, h.business)); n != 0 {
			t.Fatal("half of it was stored")
		}
		if err := s.write(t.Context(), func(tx) error { panic("s3cret") }); err == nil || strings.Contains(err.Error(), "s3cret") {
			t.Fatal(err)
		}
		record(t, s, h, payment("EXP2"))
		if got := all(t, s, h.business); len(got) != 1 || got[0].Seq != 1 {
			t.Fatalf("should carry on without a gap: %+v", got)
		}
	})
}

func TestOddTextIsStoredAndNotRefusedForever(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		p := payment("EXP\x001")
		p.Party = "Ñjeri \xff O'Brien ? \x00"
		p.Balance = nil
		for _, wantNew := range []bool{true, false} {
			r, err := s.Record(t.Context(), h.business, Event{SenderID: h.sender.ID, At: noon, Body: []byte("\x00\xff"), Problem: "test", Payments: []Payment{p}})
			must(t, err)
			if r[0].New != wantNew {
				t.Fatal(r)
			}
		}
		if got := all(t, s, h.business)[0]; got.Ref != "EXP1" || got.Party != "Ñjeri \uFFFD O'Brien ? " || got.Balance != nil {
			t.Fatalf("%+v", got)
		}
		if _, err := s.Credentials(t.Context(), "num_\x00\xff"); err != nil {
			t.Fatal("an address typed by a stranger must not cause an error:", err)
		}
	})
}

func TestCredentials(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		get := func() []Credential {
			c, err := s.Credentials(t.Context(), h.number)
			must(t, err)
			return c
		}
		c := get()
		if len(c) != 1 || c[0].Business != h.business || c[0].Secret != h.sender.Secret || c[0].MustSign ||
			!c[0].HasToken(h.sender.Token) || c[0].HasToken("") || c[0].HasToken(h.sender.Token+"x") {
			t.Fatal("wrong credentials")
		}
		var token, sealed string
		must(t, s.queryRow(t.Context(), `SELECT token_hash, sealed_secret FROM senders`).Scan(&token, &sealed))
		if strings.Contains(token+sealed, h.sender.Token) || strings.Contains(token+sealed, h.sender.Secret) {
			t.Fatal("stored in the clear")
		}

		// One signature is enough to demand them from then on.
		for _, signed := range []bool{true, false} {
			_, err := s.Record(t.Context(), h.business, Event{SenderID: h.sender.ID, At: noon, Signed: signed})
			must(t, err)
			if !get()[0].MustSign {
				t.Fatal("must keep signing")
			}
		}

		must(t, s.RevokeSender(t.Context(), h.business, h.sender.ID))
		must(t, s.RevokeSender(t.Context(), h.business, h.sender.ID))
		if len(get()) != 0 {
			t.Fatal("still accepted after it was revoked")
		}
		if _, err := s.Record(t.Context(), h.business, Event{SenderID: h.sender.ID, At: noon}); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
}

func TestEverythingIsThereAfterARestart(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		record(t, s, h, payment("EXP1"))
		must(t, s.Close())
		if _, err := s.CreateBusiness(t.Context(), "x"); !errors.Is(err, ErrClosed) {
			t.Fatal(err)
		}
		s = open(t, o)
		if len(all(t, s, h.business)) != 1 {
			t.Fatal("lost")
		}
		if c, err := s.Credentials(t.Context(), h.number); err != nil || c[0].Secret != h.sender.Secret {
			t.Fatal(err)
		}
	})
}

func TestASecondServerRefusesToStart(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		second := o
		if o.DatabaseURL != "" {
			second = options(t) // on another computer
			second.DatabaseURL = o.DatabaseURL
		}
		if _, err := Open(t.Context(), second); !errors.Is(err, ErrInUse) {
			t.Fatal(err)
		}
		newShop(t, s) // the first is not disturbed
		must(t, s.Close())
		open(t, o)
	})
}

func TestRefusesAMissingOrWrongKey(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		must(t, open(t, o).Close())
		right := o.KeyFile

		o.KeyFile = right + "-gone"
		if _, err := Open(t.Context(), o); err == nil || !strings.Contains(err.Error(), "is missing") {
			t.Fatal(err)
		}
		if _, err := os.Stat(o.KeyFile); err == nil {
			t.Fatal("made a new key quietly")
		}

		fresh := options(t)
		must(t, open(t, fresh).Close())
		o.KeyFile = fresh.KeyFile
		if _, err := Open(t.Context(), o); err == nil || !strings.Contains(err.Error(), "another database") {
			t.Fatal(err)
		}

		o.KeyFile = right
		open(t, o)
	})
}

// Going back one version must work, so tables from a newer server are not an error.
func TestOpensADatabaseThatANewerServerUpdated(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		must(t, s.write(t.Context(), func(x tx) error {
			if err := x.exec(`ALTER TABLE payments ADD COLUMN later TEXT`); err != nil {
				return err
			}
			return x.exec(`INSERT INTO goose_db_version (version_id, is_applied) VALUES (?, ?)`, 99999, true)
		}))
		must(t, s.Close())
		s = open(t, o)
		record(t, s, newShop(t, s), payment("EXP1"))
	})
}

// A phone deletes its copy once we answer, so these settings are a promise and not a detail.
func TestCommitsSurviveAPowerCut(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		query, want := `PRAGMA synchronous`, "2"
		if o.DatabaseURL != "" {
			_, err := s.db.Exec(`DO $$ BEGIN EXECUTE format('ALTER DATABASE %I SET synchronous_commit = off', current_database()); END $$`)
			must(t, err)
			must(t, s.Close())
			s = open(t, o)
			query, want = `SHOW synchronous_commit`, "on"
		}
		var got string
		must(t, s.write(t.Context(), func(x tx) error { return x.queryRow(query).Scan(&got) }))
		if got != want {
			t.Fatal(got)
		}
	})
}

func TestTheDatabaseFileIsPrivate(t *testing.T) {
	o := options(t)
	newShop(t, open(t, o))
	files, err := filepath.Glob(filepath.Join(o.DataDir, "*"))
	must(t, err)
	if len(files) < 4 {
		t.Fatal(files)
	}
	for _, f := range files {
		if info, err := os.Stat(f); err != nil || info.Mode().Perm()&0o077 != 0 {
			t.Error(f, info.Mode(), err)
		}
	}
}

func TestPostgresConnectionLost(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		if o.DatabaseURL == "" {
			t.Skip("SQLite has no connection to lose")
		}
		s := open(t, o)
		h := newShop(t, s)
		cut := func() {
			_, err := s.db.Exec(`SELECT pg_terminate_backend(pid) FROM pg_locks WHERE locktype = 'advisory' AND granted
				AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`)
			must(t, err)
			time.Sleep(100 * time.Millisecond)
		}
		cut()
		record(t, s, h, payment("EXP1"))

		// Another server takes over while we are cut off. We must stop writing, or both would.
		cut()
		second := options(t)
		second.DatabaseURL, second.KeyFile = o.DatabaseURL, o.KeyFile
		s2 := open(t, second)
		if _, err := s.CreateBusiness(t.Context(), "x"); !errors.Is(err, ErrInUse) {
			t.Fatal("wrote without the lock:", err)
		}
		must(t, s2.Close())
		record(t, s, h, payment("EXP2"))
	})
}

func TestAnAddressErrorDoesNotRepeatThePassword(t *testing.T) {
	for _, address := range []string{"postgres://u:s3cret@host:bad/db", "postgres://u:s3cret@127.0.0.1:1/db"} {
		o := options(t)
		o.DatabaseURL = address
		if _, err := Open(t.Context(), o); err == nil || strings.Contains(err.Error(), "s3cret") {
			t.Fatal(err)
		}
	}
}

// Businesses are kept apart.

// serverWide are the methods that take no business, and why that is right.
var serverWide = map[string]string{
	"CreateBusiness": "makes one",
	"Businesses":     "for the server's owner",
	"Credentials":    "finds the business that a request is for",
	"Ping":           "reads nothing",
	"Close":          "reads nothing",
}

// apart has one case for each method that takes a business. It is given two shops, each with a
// payment, and uses mine to reach for theirs.
var apart = map[string]func(t *testing.T, s *Store, mine, theirs shop){
	"AddNumber": func(t *testing.T, s *Store, _, _ shop) {
		_, err := s.AddNumber(t.Context(), "biz_none", "x", "x")
		wantNotFound(t, err)
	},
	"Numbers": func(t *testing.T, s *Store, mine, _ shop) {
		n, err := s.Numbers(t.Context(), mine.business)
		if err != nil || len(n) != 1 || n[0].ID != mine.number {
			t.Fatal(n, err)
		}
	},
	"AddSender": func(t *testing.T, s *Store, mine, theirs shop) {
		_, err := s.AddSender(t.Context(), mine.business, theirs.number)
		wantNotFound(t, err)
	},
	"RevokeSender": func(t *testing.T, s *Store, mine, theirs shop) {
		wantNotFound(t, s.RevokeSender(t.Context(), mine.business, theirs.sender.ID))
		if c, err := s.Credentials(t.Context(), theirs.number); err != nil || len(c) != 1 {
			t.Fatal("their sender was revoked", err)
		}
	},
	"Record": func(t *testing.T, s *Store, mine, theirs shop) {
		_, err := s.Record(t.Context(), mine.business, Event{SenderID: theirs.sender.ID, At: noon, Payments: []Payment{payment("EXP9")}})
		wantNotFound(t, err)
		if len(all(t, s, mine.business)) != 1 || len(all(t, s, theirs.business)) != 1 {
			t.Fatal("something was stored")
		}
	},
	"PaymentsAfter": func(t *testing.T, s *Store, mine, theirs shop) {
		// Both have a payment with the same code, as when one shop pays the other.
		m, h := all(t, s, mine.business), all(t, s, theirs.business)
		if len(m) != 1 || len(h) != 1 || m[0].ID == h[0].ID || m[0].NumberID != mine.number {
			t.Fatal(m, h)
		}
	},
}

func wantNotFound(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, ErrNotFound) {
		t.Fatal("want not found, got", err)
	}
}

func TestBusinessesAreKeptApart(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		for name, check := range apart {
			t.Run(name, func(t *testing.T) {
				mine, theirs := newShop(t, s), newShop(t, s)
				record(t, s, mine, payment("EXP1"))
				record(t, s, theirs, payment("EXP1"))
				check(t, s, mine, theirs)
			})
		}
		t.Run("the tables refuse a mix", func(t *testing.T) {
			mine, theirs := newShop(t, s), newShop(t, s)
			if err := s.write(t.Context(), func(x tx) error {
				_, err := x.recordPayment(mine.business, theirs.number, payment("EXP9"))
				return err
			}); err == nil {
				t.Fatal("stored one business's payment under another's number")
			}
		})
	})
}

func TestNoMethodSkipsTheCheckAbove(t *testing.T) {
	var names []string
	for m := range reflect.TypeFor[*Store]().Methods() {
		names = append(names, m.Name)
		takesBusiness := false
		for in := range m.Type.Ins() {
			takesBusiness = takesBusiness || in == reflect.TypeFor[BusinessID]()
		}
		switch _, tested := apart[m.Name]; {
		case takesBusiness && !tested:
			t.Errorf("%s takes a business but has no case in apart", m.Name)
		case !takesBusiness && serverWide[m.Name] == "":
			t.Errorf("%s takes no business: add a BusinessID, or say why not in serverWide", m.Name)
		}
	}
	for name := range apart {
		if !slices.Contains(names, name) {
			t.Errorf("%s is gone", name)
		}
	}
}

func TestACallerThatLeavesIsNotWaitedFor(t *testing.T) {
	s := open(t, options(t))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.write(ctx, func(tx) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	newShop(t, s)
}
