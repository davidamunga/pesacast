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

var flushedByDefault = FlushDisk

func TestMain(m *testing.M) {
	FlushDisk = false // TestTheDiskIsFlushed tests it
	m.Run()
}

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

func pay(ref string) Payment {
	balance := int64(100_050)
	return Payment{Ref: ref, Time: noon, Direction: "received", Account: "mpesa", Type: "mpesa_txn", Currency: "KES", Amount: 50_000, Party: "TEST SENDER", Balance: &balance}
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
		first := record(t, s, h, pay("EXP1"))[0]
		again := record(t, s, h, pay("EXP1"))[0]
		if !first.New || again.New || first.ID != again.ID {
			t.Fatal(first, again)
		}
		got := all(t, s, h.business)
		if len(got) != 1 || got[0].ID != first.ID || got[0].NumberID != h.number || !reflect.DeepEqual(got[0].Payment, pay("EXP1")) {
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
		if record(t, s, desktop, pay("EXP1"))[0].New {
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
		out := pay("EXP1")
		out.Direction = "sent"
		record(t, s, h, out)
		record(t, s, h, pay("EXP1"))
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
				p := pay("EXP" + string(rune('A'+i/2%26)) + string(rune('A'+i/2/26)))
				if _, err := s.Record(t.Context(), h.business, Event{SenderID: h.sender.ID, At: noon, Payments: []Payment{p}}); err != nil {
					t.Error(err)
				}
			})
			wg.Go(func() {
				// Refused ones in the same commits must not disturb the rest.
				if _, err := s.Record(t.Context(), other.business, Event{SenderID: h.sender.ID, At: noon, Payments: []Payment{pay("X")}}); !errors.Is(err, ErrNotFound) {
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
			if _, err := x.recordPayment(h.business, h.number, pay("EXP1")); err != nil {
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
		record(t, s, h, pay("EXP2"))
		if got := all(t, s, h.business); len(got) != 1 || got[0].Seq != 1 {
			t.Fatalf("should carry on without a gap: %+v", got)
		}
	})
}

func TestOddTextIsStoredAndNotRefusedForever(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		p := pay("EXP\x001")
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
		record(t, s, h, pay("EXP1"))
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
		record(t, s, newShop(t, s), pay("EXP1"))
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

// Not parallel, so no other test opens a database meanwhile.
func TestTheDiskIsFlushed(t *testing.T) {
	if !flushedByDefault {
		t.Fatal("only tests may turn this off")
	}
	FlushDisk = true
	defer func() { FlushDisk = false }()
	s := open(t, options(t))
	for _, setting := range []string{"fullfsync", "checkpoint_fullfsync"} {
		var got int
		must(t, s.write(t.Context(), func(x tx) error { return x.queryRow(`PRAGMA ` + setting).Scan(&got) }))
		if got != 1 {
			t.Error(setting, got)
		}
	}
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
		record(t, s, h, pay("EXP1"))

		// Another server takes over while we are cut off. We must stop writing, or both would.
		cut()
		second := options(t)
		second.DatabaseURL, second.KeyFile = o.DatabaseURL, o.KeyFile
		s2 := open(t, second)
		if _, err := s.CreateBusiness(t.Context(), "x"); !errors.Is(err, ErrInUse) {
			t.Fatal("wrote without the lock:", err)
		}
		must(t, s2.Close())
		record(t, s, h, pay("EXP2"))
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

func TestACommandWorksBesideARunningServer(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		visit := o
		visit.Visit = true

		// With no server running it is an ordinary start, and also makes the database.
		alone := open(t, visit)
		h := newShop(t, alone)
		record(t, alone, h, pay("EXP1"))
		must(t, alone.Close())

		running := open(t, o)
		v := open(t, visit)
		added := newShop(t, v)
		if _, err := v.Record(t.Context(), h.business, Event{SenderID: h.sender.ID, At: noon}); !errors.Is(err, ErrInUse) {
			t.Fatal("a visitor must not store payments:", err)
		}
		must(t, v.Close())
		record(t, running, added, pay("EXP2")) // the server sees what was added

		must(t, running.write(t.Context(), func(x tx) error { return x.exec(`DELETE FROM goose_db_version WHERE version_id > 0`) }))
		if _, err := Open(t.Context(), visit); err == nil || !strings.Contains(err.Error(), "older version") {
			t.Fatal("a visitor must not change the tables:", err)
		}
	})
}

func TestOldMessagesAreDeletedAndPaymentsAreNot(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		h := newShop(t, s)
		record(t, s, h, pay("EXP1"))
		must(t, s.DeleteRawEvents(t.Context(), noon))
		if count(t, s, "raw_events") != 1 {
			t.Fatal("deleted too soon")
		}
		must(t, s.DeleteRawEvents(t.Context(), noon.Add(time.Second)))
		if count(t, s, "raw_events") != 0 || len(all(t, s, h.business)) != 1 {
			t.Fatal("should delete the message and keep the payment")
		}
	})
}

// Businesses are kept apart.

func overview(t *testing.T, s *Store, b BusinessID) Overview {
	t.Helper()
	all, err := s.Overviews(t.Context(), Person{Role: Owner}, noon)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range all {
		if o.ID == b {
			return o
		}
	}
	t.Fatal("no such business")
	return Overview{}
}

// serverWide are the methods that take no business, and why that is right.
var serverWide = map[string]string{
	"CreateBusiness":      "makes one",
	"Activity":            "for the server's owner",
	"Downloaded":          "a backup is the whole server",
	"WrongPassword":       "a person is not part of a business",
	"Businesses":          "for the server's owner",
	"Overviews":           "takes the person, and finds their businesses",
	"Sessions":            "a person is not part of a business",
	"EndSessionByID":      "a person is not part of a business",
	"EndOtherSessions":    "a person is not part of a business",
	"RenamePerson":        "a person is not part of a business",
	"ChangeEmail":         "a person is not part of a business",
	"ChangePassword":      "a person is not part of a business",
	"DeleteRawEvents":     "the same limit for all",
	"UseConnectCode":      "finds the number that a code is for",
	"Credentials":         "finds the business that a request is for",
	"Ping":                "reads nothing",
	"PublicAddress":       "about the server",
	"SetPublicAddress":    "about the server",
	"ChecksForUpdates":    "about the server",
	"SetChecksForUpdates": "about the server",
	"Backup":              "the whole server, for its owner",
	"Backups":             "the whole server, for its owner",
	"OpenBackup":          "the whole server, for its owner",
	"BackupProblem":       "about the server",
	"Kind":                "about the server",
	"NeedsBackup":         "about the server",
	"Invite":              "checks each business itself",
	"Invites":             "for the server's owner",
	"RemoveInvite":        "for the server's owner",
	"CheckInvite":         "finds what a code gives",
	"Join":                "gives what the invite says",
	"People":              "for the server's owner",
	"ChangePerson":        "checks each business itself",
	"PhonesOfRemoved":     "for the server's owner",
	"Second":              "a person is not part of a business",
	"SetTwoStep":          "a person is not part of a business",
	"NewRecoveryCodes":    "a person is not part of a business",
	"TurnTwoStepOff":      "a person is not part of a business",
	"UsedSecond":          "a person is not part of a business",
	"UseCode":             "a person is not part of a business",
	"WrongCode":           "a person is not part of a business",
	"Passkeys":            "a person is not part of a business",
	"PasskeyByKey":        "a person is not part of a business",
	"AddPasskey":          "a person is not part of a business",
	"RemovePasskey":       "a person is not part of a business",
	"UsePasskey":          "a person is not part of a business",
	"StartPasskeySession": "a person is not part of a business",
	"ResetSecond":         "a person is not part of a business",
	"Seconds":             "for the server's owner",
	"SecondNeeded":        "about the server",
	"SetSecondNeeded":     "about the server",
	"SignIns":             "about the server",
	"SetSignIns":          "about the server",
	"PasskeyOwners":       "about the server",
	"Ticket":              "reads nothing",
	"OpenTicket":          "reads nothing",
	"RemovePerson":        "a person is not part of a business",
	"SignOutPerson":       "a person is not part of a business",
	"IsSetUp":             "about the server",
	"NewSetupLink":        "about the server",
	"CheckSetupLink":      "about the server",
	"SetUp":               "makes the server's owner",
	"Owners":              "they run the whole server",
	"PersonByEmail":       "a person is not part of a business",
	"NewResetLink":        "a person is not part of a business",
	"CheckResetLink":      "a person is not part of a business",
	"ResetPassword":       "a person is not part of a business",
	"StartSession":        "a person is not part of a business",
	"PersonBySession":     "a person is not part of a business",
	"EndSession":          "a person is not part of a business",
	"BrowserMark":         "a person is not part of a business",
	"IsBrowserMark":       "a person is not part of a business",
	"DeleteEnded":         "the same limit for all",
	"Close":               "reads nothing",
	"KeyByToken":          "finds the business that a key is for",
	"Provider":            "about the server",
	"SetProvider":         "about the server",
	"SetSMSLimit":         "about the server",
	"TestedProvider":      "about the server",
	"RemoveProvider":      "about the server",
	"CountMessage":        "the same limit for all",
	"UncountMessage":      "the same limit for all",
	"SMSSenders":          "for the server's owner",
	"ClaimMessage":        "for the sender of all of them, and says whose it is",
	"SettleMessage":       "takes the message, which says whose it is",
	"NextMessageAt":       "says only when there is something",
	"GiveUpOnSending":     "the same for all",
	"DeleteAlertMessages": "the same limit for all",
	"NextNote":            "for the sender of all of them, and says whose it is",
	"AlertWork":           "says only that there is something",
	"DueWebhooks":         "for the sender of all of them, which then asks per business",
	"Outbox":              "says only that there is something",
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
		_, err := s.Record(t.Context(), mine.business, Event{SenderID: theirs.sender.ID, At: noon, Payments: []Payment{pay("EXP9")}})
		wantNotFound(t, err)
		if len(all(t, s, mine.business)) != 1 || len(all(t, s, theirs.business)) != 1 {
			t.Fatal("something was stored")
		}
	},
	"CheckIn": func(t *testing.T, s *Store, mine, theirs shop) {
		wantNotFound(t, s.CheckIn(t.Context(), mine.business, theirs.sender.ID, noon, true, PhoneState{}))
		n, err := s.Number(t.Context(), theirs.business, theirs.number)
		if must(t, err); n.State != nil {
			t.Fatal("their phone checked in")
		}
	},
	"Heard": func(t *testing.T, s *Store, mine, theirs shop) {
		wantNotFound(t, s.Heard(t.Context(), mine.business, theirs.sender.ID, noon, true))
		if c, err := s.Credentials(t.Context(), theirs.number); err != nil || c[0].MustSign {
			t.Fatal("their sender was changed", err)
		}
	},
	"SetSMSSender": func(t *testing.T, s *Store, mine, theirs shop) {
		must(t, s.SetSMSSender(t.Context(), mine.business, "BARAKA"))
		all, err := s.SMSSenders(t.Context())
		must(t, err)
		for _, v := range all {
			if (v.Business.ID == mine.business) != (v.Name == "BARAKA") {
				t.Fatal(v)
			}
		}
		wantNotFound(t, s.SetSMSSender(t.Context(), "biz_none", "BARAKA"))
	},
	"SetColor": func(t *testing.T, s *Store, mine, theirs shop) {
		if err := s.SetColor(t.Context(), mine.business, "#b91c1c"); err != nil {
			t.Fatal(err)
		}
		if o := overview(t, s, mine.business); o.Color != "#b91c1c" {
			t.Fatal(o)
		}
		if o := overview(t, s, theirs.business); o.Color != "" {
			t.Fatal("their color was changed", o)
		}
		wantNotFound(t, s.SetColor(t.Context(), "biz_none", "#b91c1c"))
	},
	"SetLogo": func(t *testing.T, s *Store, mine, theirs shop) {
		var seen []string
		for _, png := range []string{"one\x00", "two"} {
			if err := s.SetLogo(t.Context(), mine.business, []byte(png)); err != nil {
				t.Fatal(err)
			}
			if got, err := s.Logo(t.Context(), mine.business); err != nil || string(got) != png {
				t.Fatal(got, err)
			}
			seen = append(seen, overview(t, s, mine.business).Logo)
		}
		if seen[0] == "" || seen[0] == seen[1] {
			t.Fatal("the version did not change", seen)
		}
		if o := overview(t, s, theirs.business); o.Logo != "" {
			t.Fatal("their logo was changed", o)
		}
		wantNotFound(t, s.SetLogo(t.Context(), "biz_none", []byte("x")))
	},
	"Logo": func(t *testing.T, s *Store, mine, theirs shop) {
		if err := s.SetLogo(t.Context(), theirs.business, []byte("theirs")); err != nil {
			t.Fatal(err)
		}
		_, err := s.Logo(t.Context(), mine.business)
		wantNotFound(t, err)
	},
	"Exported": func(t *testing.T, s *Store, mine, theirs shop) {
		must(t, s.Exported(t.Context(), mine.business))
		if e := did(t, s)[0]; e.Action != didExport || e.Business.ID != mine.business {
			t.Fatal(e)
		}
		wantNotFound(t, s.Exported(t.Context(), "biz_none"))
	},
	"RemoveLogo": func(t *testing.T, s *Store, mine, theirs shop) {
		for _, b := range []BusinessID{mine.business, theirs.business} {
			if err := s.SetLogo(t.Context(), b, []byte("x")); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.RemoveLogo(t.Context(), mine.business); err != nil {
			t.Fatal(err)
		}
		if overview(t, s, mine.business).Logo != "" || overview(t, s, theirs.business).Logo == "" {
			t.Fatal("the wrong logo was removed")
		}
	},
	"Business": func(t *testing.T, s *Store, mine, _ shop) {
		b, err := s.Business(t.Context(), mine.business)
		if err != nil || b.ID != mine.business {
			t.Fatal(b, err)
		}
		_, err = s.Business(t.Context(), "biz_none")
		wantNotFound(t, err)
	},
	"Payments": func(t *testing.T, s *Store, mine, theirs shop) {
		if p, err := s.Payments(t.Context(), mine.business, FullView(), Filter{}, 10); err != nil || len(p) != 1 || p[0].NumberID != mine.number {
			t.Fatal(p, err)
		}
		for _, f := range []Filter{{NumberID: theirs.number}, {Before: all(t, s, theirs.business)[0].ID}} {
			if p, err := s.Payments(t.Context(), mine.business, FullView(), f, 10); err != nil || len(p) != 0 {
				t.Fatal(f, p, err)
			}
		}
	},
	"Payment": func(t *testing.T, s *Store, mine, theirs shop) {
		_, err := s.Payment(t.Context(), mine.business, FullView(), all(t, s, theirs.business)[0].ID)
		wantNotFound(t, err)
	},
	"Search": func(t *testing.T, s *Store, mine, _ shop) {
		for _, text := range []string{"EXP1", "500"} { // 500 also goes through the OR
			if p, err := s.Search(t.Context(), mine.business, FullView(), text, 10); err != nil || len(p) != 1 || p[0].NumberID != mine.number {
				t.Fatal(p, err)
			}
		}
	},
	"Totals": func(t *testing.T, s *Store, mine, _ shop) {
		d, err := s.Totals(t.Context(), mine.business, everything, "", Period{Start: noon.Add(-time.Hour), Step: time.Hour, Steps: 2, Back: 24 * time.Hour}, noon)
		if err != nil || d.Accounts[0].Count != 1 || d.Sums[1] != 50_000 || len(d.Numbers) != 1 || d.Numbers[0].ID != mine.number {
			t.Fatal(d, err)
		}
	},
	"RenameBusiness": func(t *testing.T, s *Store, mine, theirs shop) {
		must(t, s.RenameBusiness(t.Context(), mine.business, "Mine"))
		if b, err := s.Business(t.Context(), theirs.business); err != nil || b.Name == "Mine" {
			t.Fatal(b, err)
		}
		wantNotFound(t, s.RenameBusiness(t.Context(), "biz_none", "x"))
	},
	"Number": func(t *testing.T, s *Store, mine, theirs shop) {
		_, err := s.Number(t.Context(), mine.business, theirs.number)
		wantNotFound(t, err)
	},
	"ChangeNumber": func(t *testing.T, s *Store, mine, theirs shop) {
		wantNotFound(t, s.ChangeNumber(t.Context(), mine.business, theirs.number, "x", "x"))
		if n, err := s.Number(t.Context(), theirs.business, theirs.number); err != nil || n.Name == "x" {
			t.Fatal(n, err)
		}
	},
	"RemoveNumber": func(t *testing.T, s *Store, mine, theirs shop) {
		wantNotFound(t, s.RemoveNumber(t.Context(), mine.business, theirs.number))
		if c, err := s.Credentials(t.Context(), theirs.number); err != nil || len(c) != 1 {
			t.Fatal("their phone was stopped", err)
		}
	},
	"ReplaceSender": func(t *testing.T, s *Store, mine, theirs shop) {
		_, err := s.ReplaceSender(t.Context(), mine.business, theirs.number)
		wantNotFound(t, err)
		if c, err := s.Credentials(t.Context(), theirs.number); err != nil || len(c) != 1 {
			t.Fatal("their phone was stopped", err)
		}
	},
	"NewConnectCode": func(t *testing.T, s *Store, mine, theirs shop) {
		_, err := s.NewConnectCode(t.Context(), mine.business, theirs.sender, noon)
		wantNotFound(t, err)
	},
	"Reach": func(t *testing.T, s *Store, mine, theirs shop) {
		p := give(t, s, Manager, mine.business, mine.number)
		if v, err := s.Reach(t.Context(), mine.business, p); err != nil || v.EveryNumber || !v.Allows(mine.number) || v.Allows(theirs.number) {
			t.Fatal(v, err)
		}
		_, err := s.Reach(t.Context(), theirs.business, p)
		wantNotFound(t, err)
		_, err = s.Reach(t.Context(), "biz_none", Person{Role: Owner})
		wantNotFound(t, err)
	},
	"Watch": func(t *testing.T, s *Store, mine, theirs shop) {
		changed, stop := s.Watch(mine.business, "per_1")
		defer stop()
		record(t, s, theirs, pay("EXP2"))
		select {
		case <-changed:
			t.Fatal("told about another business")
		default:
		}
	},
	"AddKey": func(t *testing.T, s *Store, mine, theirs shop) {
		_, _, err := s.AddKey(t.Context(), mine.business, "x", Access{Numbers: []string{theirs.number}})
		wantNotFound(t, err)
		_, _, err = s.AddKey(t.Context(), "biz_none", "x", everything)
		wantNotFound(t, err)
	},
	"Keys": func(t *testing.T, s *Store, mine, theirs shop) {
		addKey(t, s, theirs, everything)
		if k, err := s.Keys(t.Context(), mine.business); err != nil || len(k) != 0 {
			t.Fatal(k, err)
		}
	},
	"RemoveKey": func(t *testing.T, s *Store, mine, theirs shop) {
		id, token := addKey(t, s, theirs, everything)
		wantNotFound(t, s.RemoveKey(t.Context(), mine.business, id))
		_, _, err := s.KeyByToken(t.Context(), token, noon)
		must(t, err)
	},
	"PaymentsFor": func(t *testing.T, s *Store, mine, theirs shop) {
		if p, err := s.PaymentsFor(t.Context(), mine.business, everything, Query{Ref: "EXP1"}, 10); err != nil || len(p) != 1 || p[0].NumberID != mine.number {
			t.Fatal(p, err)
		}
		if p, err := s.PaymentsFor(t.Context(), mine.business, Access{Numbers: []string{theirs.number}}, Query{}, 10); err != nil || len(p) != 0 {
			t.Fatal(p, err)
		}
	},
	"LastSeq": func(t *testing.T, s *Store, mine, theirs shop) {
		record(t, s, theirs, pay("MORE"))
		if a, err := s.LastSeq(t.Context(), mine.business); err != nil || a != 1 {
			t.Fatal(a, err)
		}
	},
	"PaymentFor": func(t *testing.T, s *Store, mine, theirs shop) {
		_, err := s.PaymentFor(t.Context(), mine.business, everything, all(t, s, theirs.business)[0].ID)
		wantNotFound(t, err)
	},
	"AddWebhook": func(t *testing.T, s *Store, mine, theirs shop) {
		_, _, err := s.AddWebhook(t.Context(), mine.business, "x", "https://x", Access{Numbers: []string{theirs.number}})
		wantNotFound(t, err)
	},
	"Webhooks": func(t *testing.T, s *Store, mine, theirs shop) {
		addWebhook(t, s, theirs, everything)
		if w, err := s.Webhooks(t.Context(), mine.business); err != nil || len(w) != 0 {
			t.Fatal(w, err)
		}
	},
	"Webhook": func(t *testing.T, s *Store, mine, theirs shop) {
		_, err := s.Webhook(t.Context(), mine.business, addWebhook(t, s, theirs, everything))
		wantNotFound(t, err)
	},
	"Target": func(t *testing.T, s *Store, mine, theirs shop) {
		_, err := s.Target(t.Context(), mine.business, addWebhook(t, s, theirs, everything))
		wantNotFound(t, err)
	},
	"ChangeWebhook": func(t *testing.T, s *Store, mine, theirs shop) {
		id := addWebhook(t, s, theirs, everything)
		wantNotFound(t, s.ChangeWebhook(t.Context(), mine.business, id, "x", "https://mine", everything))
		if w, err := s.Webhook(t.Context(), theirs.business, id); err != nil || w.URL != hook || w.Name != "Shop" {
			t.Fatal(w, err)
		}
		own := addWebhook(t, s, mine, everything)
		wantNotFound(t, s.ChangeWebhook(t.Context(), mine.business, own, "x", hook, Access{Numbers: []string{theirs.number}}))
	},
	"NewWebhookSecret": func(t *testing.T, s *Store, mine, theirs shop) {
		_, err := s.NewWebhookSecret(t.Context(), mine.business, addWebhook(t, s, theirs, everything))
		wantNotFound(t, err)
	},
	"RemoveWebhook": func(t *testing.T, s *Store, mine, theirs shop) {
		id := addWebhook(t, s, theirs, everything)
		wantNotFound(t, s.RemoveWebhook(t.Context(), mine.business, id))
		_, err := s.Webhook(t.Context(), theirs.business, id)
		must(t, err)
	},
	"PauseWebhook": func(t *testing.T, s *Store, mine, theirs shop) {
		wantNotFound(t, s.PauseWebhook(t.Context(), mine.business, addWebhook(t, s, theirs, everything)))
	},
	"StartWebhook": func(t *testing.T, s *Store, mine, theirs shop) {
		wantNotFound(t, s.StartWebhook(t.Context(), mine.business, addWebhook(t, s, theirs, everything), hook))
	},
	"NextOutgoing": func(t *testing.T, s *Store, mine, theirs shop) {
		id := addWebhook(t, s, theirs, everything)
		record(t, s, theirs, pay("EXP2"))
		_, err := s.NextOutgoing(t.Context(), mine.business, id)
		wantNotFound(t, err)
	},
	"Settle": func(t *testing.T, s *Store, mine, theirs shop) {
		id := addWebhook(t, s, theirs, everything)
		record(t, s, theirs, pay("EXP2"))
		o, err := s.NextOutgoing(t.Context(), theirs.business, id)
		must(t, err)
		w, err := s.Webhook(t.Context(), theirs.business, id)
		must(t, err)
		must(t, s.Settle(t.Context(), mine.business, w, o.ID, Outcome{At: noon, State: Delivered}))
		if w, err := s.Webhook(t.Context(), theirs.business, id); err != nil || w.Waiting != 1 || !w.DeliveredAt.IsZero() {
			t.Fatal(w, err)
		}
	},
	"Deliveries": func(t *testing.T, s *Store, mine, theirs shop) {
		_, err := s.Deliveries(t.Context(), mine.business, addWebhook(t, s, theirs, everything), false, 10)
		wantNotFound(t, err)
	},
	"SendAgain": func(t *testing.T, s *Store, mine, theirs shop) {
		id := addWebhook(t, s, theirs, everything)
		wantNotFound(t, s.SendAgain(t.Context(), mine.business, id, ""))
		wantNotFound(t, s.SendAgain(t.Context(), mine.business, id, record(t, s, theirs, pay("EXP2"))[0].ID))
	},
	"Recipients": func(t *testing.T, s *Store, mine, theirs shop) {
		addRecipient(t, s, theirs, Email, "a@example.com")
		if r, err := s.Recipients(t.Context(), mine.business); err != nil || len(r) != 0 {
			t.Fatal(r, err)
		}
	},
	"Recipient": func(t *testing.T, s *Store, mine, theirs shop) {
		_, err := s.Recipient(t.Context(), mine.business, addRecipient(t, s, theirs, Email, "a@example.com").ID)
		wantNotFound(t, err)
	},
	"AddRecipients": func(t *testing.T, s *Store, mine, theirs shop) {
		_, err := s.AddRecipients(t.Context(), "biz_none", Recipient{Kind: Email, Name: "x", Address: "a@example.com"})
		wantNotFound(t, err)
	},
	"RemoveRecipient": func(t *testing.T, s *Store, mine, theirs shop) {
		r := addRecipient(t, s, theirs, Email, "a@example.com")
		wantNotFound(t, s.RemoveRecipient(t.Context(), mine.business, r.ID))
	},
	"TestedRecipient": func(t *testing.T, s *Store, mine, theirs shop) {
		r := addRecipient(t, s, theirs, Email, "a@example.com")
		wantNotFound(t, s.TestedRecipient(t.Context(), mine.business, r.ID, noon))
	},
	"Alerts": func(t *testing.T, s *Store, mine, theirs shop) {
		addAlert(t, s, theirs, addRecipient(t, s, theirs, Email, "a@example.com"))
		if a, err := s.Alerts(t.Context(), mine.business); err != nil || len(a) != 0 {
			t.Fatal(a, err)
		}
	},
	"Alert": func(t *testing.T, s *Store, mine, theirs shop) {
		_, err := s.Alert(t.Context(), mine.business, addAlert(t, s, theirs).ID)
		wantNotFound(t, err)
	},
	"AddAlert": func(t *testing.T, s *Store, mine, theirs shop) {
		_, err := s.AddAlert(t.Context(), mine.business, Alert{Name: "x", NumberID: theirs.number}, noon)
		wantNotFound(t, err)
		_, err = s.AddAlert(t.Context(), mine.business, Alert{Name: "x", Actions: []Action{{addRecipient(t, s, theirs, Email, "a@example.com").ID, "x"}}}, noon)
		wantNotFound(t, err)
	},
	"ChangeAlert": func(t *testing.T, s *Store, mine, theirs shop) {
		wantNotFound(t, s.ChangeAlert(t.Context(), mine.business, addAlert(t, s, theirs)))
		own := addAlert(t, s, mine)
		own.Actions = []Action{{addRecipient(t, s, theirs, Email, "a@example.com").ID, "x"}}
		wantNotFound(t, s.ChangeAlert(t.Context(), mine.business, own))
	},
	"RemoveAlert": func(t *testing.T, s *Store, mine, theirs shop) {
		wantNotFound(t, s.RemoveAlert(t.Context(), mine.business, addAlert(t, s, theirs).ID))
	},
	"StartAlert": func(t *testing.T, s *Store, mine, theirs shop) {
		wantNotFound(t, s.StartAlert(t.Context(), mine.business, addAlert(t, s, theirs).ID, noon))
	},
	"PauseAlert": func(t *testing.T, s *Store, mine, theirs shop) {
		wantNotFound(t, s.PauseAlert(t.Context(), mine.business, addAlert(t, s, theirs).ID))
	},
	"AlertResults": func(t *testing.T, s *Store, mine, theirs shop) {
		_, err := s.AlertResults(t.Context(), mine.business, addAlert(t, s, theirs).ID, false, 10)
		wantNotFound(t, err)
	},
	"MakeMessages": func(t *testing.T, s *Store, mine, theirs shop) {
		r := addRecipient(t, s, theirs, Email, "a@example.com")
		a := addAlert(t, s, theirs, r)
		p := record(t, s, theirs, pay("EXP2"))[0].ID
		wantNotFound(t, s.MakeMessages(t.Context(), mine.business, p, nil, noon))
		addAlert(t, s, mine)
		own := record(t, s, mine, pay("EXP2"))[0].ID
		must(t, s.MakeMessages(t.Context(), mine.business, own, []Message{{AlertID: a.ID, Recipient: r}}, noon))
		if got, err := s.AlertResults(t.Context(), theirs.business, a.ID, false, 10); err != nil || len(got) != 0 {
			t.Fatal(got, err)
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
				record(t, s, mine, pay("EXP1"))
				record(t, s, theirs, pay("EXP1"))
				check(t, s, mine, theirs)
			})
		}
		t.Run("the tables refuse a mix", func(t *testing.T) {
			mine, theirs := newShop(t, s), newShop(t, s)
			if err := s.write(t.Context(), func(x tx) error {
				_, err := x.recordPayment(mine.business, theirs.number, pay("EXP9"))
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

func TestReplacingAPhone(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		ctx := t.Context()
		h := newShop(t, s)
		works := func(d NewSender) bool {
			t.Helper()
			err := s.Heard(ctx, h.business, d.ID, noon, false)
			if err != nil && !errors.Is(err, ErrNotFound) {
				t.Fatal(err)
			}
			return err == nil
		}
		waiting := func() bool {
			t.Helper()
			n, err := s.Number(ctx, h.business, h.number)
			must(t, err)
			return n.Waiting
		}
		if !waiting() || !works(h.sender) || waiting() {
			t.Fatal("the first phone")
		}
		lost, err := s.ReplaceSender(ctx, h.business, h.number)
		must(t, err)
		next, err := s.ReplaceSender(ctx, h.business, h.number)
		must(t, err)
		if !waiting() || works(lost) || !works(h.sender) {
			t.Fatal("the old phone must go on until the new one is there")
		}
		desktop, err := s.AddSender(ctx, h.business, h.number)
		must(t, err)
		record(t, s, shop{h.business, h.number, next}, pay("EXP1"))
		if waiting() || works(h.sender) || works(desktop) || !works(next) {
			t.Fatal("only the new phone should work now")
		}
		// It replaced once. One that is added later stays.
		desktop, err = s.AddSender(ctx, h.business, h.number)
		must(t, err)
		if !works(next) || !works(desktop) {
			t.Fatal("a second sender was stopped")
		}
	})
}

func TestRemovingANumber(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		ctx := t.Context()
		h := newShop(t, s)
		record(t, s, h, pay("EXP1"))
		must(t, s.ChangeNumber(ctx, h.business, h.number, "Moi Avenue", "0711"))
		if o, err := s.Overviews(ctx, Person{Role: Owner}, noon); err != nil || len(o) != 1 || o[0].Numbers != 1 || o[0].Received != 50_000 {
			t.Fatal(o, err)
		}
		if o, err := s.Overviews(ctx, Person{Role: Owner}, noon.Add(time.Second)); err != nil || o[0].Received != 0 {
			t.Fatal(o, err)
		}
		must(t, s.RemoveNumber(ctx, h.business, h.number))
		wantNotFound(t, s.Heard(ctx, h.business, h.sender.ID, noon, false))
		wantNotFound(t, s.RemoveNumber(ctx, h.business, h.number))
		wantNotFound(t, s.ChangeNumber(ctx, h.business, h.number, "x", "x"))
		_, err := s.ReplaceSender(ctx, h.business, h.number)
		wantNotFound(t, err)
		if n, err := s.Numbers(ctx, h.business); err != nil || len(n) != 0 {
			t.Fatal(n, err)
		}
		if p := all(t, s, h.business); len(p) != 1 || p[0].NumberName != "Moi Avenue" {
			t.Fatal("its payments must stay", p)
		}
	})
}

func TestAPhoneSaysHowItIs(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s, ctx := open(t, o), t.Context()
		h := newShop(t, s)
		state := func() *PhoneState {
			t.Helper()
			n, err := s.Number(ctx, h.business, h.number)
			must(t, err)
			all, err := s.Numbers(ctx, h.business)
			must(t, err)
			if len(all) != 1 || !reflect.DeepEqual(all[0], n) {
				t.Fatalf("%+v and %+v", all, n)
			}
			return n.State
		}
		must(t, s.Heard(ctx, h.business, h.sender.ID, noon, false))
		if state() != nil {
			t.Fatal("a phone that never checked in")
		}
		six := 6
		must(t, s.CheckIn(ctx, h.business, h.sender.ID, noon, false, PhoneState{Battery: &six, Reads: true, Unsent: 2, Version: "0.16.0"}))
		// A payment is contact too, and says nothing new about the phone.
		must(t, s.Heard(ctx, h.business, h.sender.ID, noon.Add(time.Minute), false))
		if got, want := state(), (&PhoneState{Heard: noon.Add(time.Minute), Battery: &six, Reads: true, Unsent: 2, Version: "0.16.0"}); !reflect.DeepEqual(got, want) {
			t.Fatalf("%+v, want %+v", got, want)
		}
		must(t, s.CheckIn(ctx, h.business, h.sender.ID, noon.Add(time.Hour), false, PhoneState{Charging: true}))
		if got, want := state(), (&PhoneState{Heard: noon.Add(time.Hour), Charging: true}); !reflect.DeepEqual(got, want) {
			t.Fatalf("%+v, want %+v", got, want)
		}

		// The old phone goes on until the new one makes contact, and is forgotten then.
		d, err := s.ReplaceSender(ctx, h.business, h.number)
		must(t, err)
		if state() == nil {
			t.Fatal("the old phone still works")
		}
		must(t, s.Heard(ctx, h.business, d.ID, noon.Add(2*time.Hour), false))
		if state() != nil {
			t.Fatal("that was the old phone")
		}
	})
}
