package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/davidamunga/pesacast/server/internal/payment"
)

func threeAM(day int) time.Time { return time.Date(2026, 12, day, 3, 0, 0, 0, payment.Nairobi) }

func TestBackupWhilePaymentsArrive(t *testing.T) {
	t.Parallel()
	o := options(t)
	s := open(t, o)
	h := newShop(t, s)
	record(t, s, h, pay("BEFORE"))
	stop, started := make(chan struct{}), make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := 0; ; i++ {
			if _, err := s.Record(t.Context(), h.business, Event{SenderID: h.sender.ID, At: noon, Body: []byte("{}"), Payments: []Payment{pay("EXP" + strconv.Itoa(i))}}); err != nil {
				t.Error(err)
			}
			if i == 0 {
				close(started)
			}
			select {
			case <-stop:
				return
			default:
			}
		}
	})
	<-started
	b, err := s.Backup(t.Context(), threeAM(29))
	close(stop)
	wg.Wait()
	must(t, err)
	if b.Name != "pesacast-2026-12-29-0300.db" || !b.At.Equal(threeAM(29)) || b.Size == 0 {
		t.Fatal(b)
	}
	info, err := os.Stat(filepath.Join(o.DataDir, "backups", b.Name))
	must(t, err)
	if info.Mode().Perm() != 0o600 || info.Size() != b.Size {
		t.Fatal(info.Mode(), info.Size())
	}

	to := options(t)
	_, err = Restore(t.Context(), to, RestoreOptions{From: filepath.Join(o.DataDir, "backups", b.Name), KeyFile: o.KeyFile}, noon)
	must(t, err)
	r := open(t, to)
	got, now := all(t, r, h.business), all(t, s, h.business)
	if len(got) < 2 || len(got) > len(now) || got[0].Ref != "BEFORE" {
		t.Fatal(len(got), len(now))
	}
}

func TestKeepsOneBackupADayForAWeek(t *testing.T) {
	t.Parallel()
	o := options(t)
	s := open(t, o)
	if need, err := s.NeedsBackup(threeAM(1)); err != nil || !need {
		t.Fatal("a new server needs one", err)
	}
	folder := filepath.Join(o.DataDir, "backups")
	must(t, os.MkdirAll(folder, 0o700))
	must(t, os.WriteFile(filepath.Join(folder, "mine.txt"), nil, 0o600))
	old, recent := filepath.Join(folder, unfinished+"1"), filepath.Join(folder, unfinished+"2")
	must(t, os.WriteFile(old, nil, 0o600))
	must(t, os.WriteFile(recent, nil, 0o600))
	must(t, os.Chtimes(old, time.Time{}, time.Now().Add(-2*time.Hour)))
	for day := range 9 {
		_, err := s.Backup(t.Context(), threeAM(day+1))
		must(t, err)
	}
	_, err := s.Backup(t.Context(), threeAM(9).Add(8*time.Hour))
	must(t, err)
	list, err := s.Backups()
	must(t, err)
	var names []string
	for _, b := range list {
		names = append(names, strings.TrimSuffix(strings.TrimPrefix(b.Name, "pesacast-2026-12-"), ".db"))
	}
	if got := strings.Join(names, " "); got != "09-1100 08-0300 07-0300 06-0300 05-0300 04-0300 03-0300" {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(folder, "mine.txt")); err != nil {
		t.Fatal("deleted a file that is not a backup")
	}
	if _, err := os.Stat(old); err == nil {
		t.Fatal("kept an unfinished backup")
	}
	if _, err := os.Stat(recent); err != nil {
		t.Fatal("deleted a backup that is being made")
	}

	for at, want := range map[time.Time]bool{
		threeAM(9).Add(9 * time.Hour):  false,
		threeAM(10).Add(-time.Minute):  false,
		threeAM(10):                    true,
		threeAM(12).Add(5 * time.Hour): true, // it was off for days
	} {
		if need, err := s.NeedsBackup(at); err != nil || need != want {
			t.Error(at, need, err)
		}
	}
	for _, name := range []string{"../pesacast.db", "mine.txt", "", ".", "pesacast-2026-12-01-0300.db", "pesacast-2026-12-09-1100.db/../../secret.key"} {
		if f, err := s.OpenBackup(name); !errors.Is(err, ErrNotFound) {
			t.Error(name, f, err)
		}
	}
	f, err := s.OpenBackup("pesacast-2026-12-09-1100.db")
	must(t, err)
	f.Close()
}

// made is a server with one payment in its backup, and one more after it.
func made(t *testing.T) (o Options, h shop, session string) {
	o = options(t)
	s := open(t, o)
	h = newShop(t, s)
	_, session = setUp(t, s)
	record(t, s, h, pay("SAVED"))
	_, err := s.Backup(t.Context(), threeAM(29))
	must(t, err)
	record(t, s, h, pay("LATER"))
	must(t, s.Close())
	return o, h, session
}

const saved = "pesacast-2026-12-29-0300.db"

func TestRestore(t *testing.T) {
	t.Parallel()
	o, h, session := made(t)
	done, err := Restore(t.Context(), o, RestoreOptions{From: saved}, noon)
	must(t, err)
	if done.Disconnected || done.Old == "" {
		t.Fatal(done)
	}
	s := open(t, o)
	if got := all(t, s, h.business); len(got) != 1 || got[0].Ref != "SAVED" {
		t.Fatal(got)
	}
	if c, err := s.Credentials(t.Context(), h.number); err != nil || len(c) != 1 || c[0].Secret != h.sender.Secret {
		t.Fatal("the phone does not work any more", err)
	}
	if _, err := s.PersonBySession(t.Context(), session, noon); !errors.Is(err, ErrNotFound) {
		t.Fatal("an old session works again", err)
	}
	// What was there is kept, and works too.
	before := open(t, Options{DataDir: done.Old, KeyFile: filepath.Join(done.Old, "secret.key")})
	if got := all(t, before, h.business); len(got) != 2 {
		t.Fatal(got)
	}
	if left, _ := filepath.Glob(filepath.Join(o.DataDir, ".restore-*")); len(left) > 0 {
		t.Fatal(left)
	}
}

func TestRestoreKeepsTheLastPaymentsOfAServerThatWasKilled(t *testing.T) {
	t.Parallel()
	o, h, _ := made(t)
	s := open(t, o)
	record(t, s, h, pay("LAST"))
	// As after a power cut: the last payment is only in the -wal file.
	killed := options(t)
	for _, name := range []string{databaseFile, databaseFile + "-wal", "secret.key"} {
		must(t, copyFile(filepath.Join(o.DataDir, name), filepath.Join(killed.DataDir, name)))
	}
	done, err := Restore(t.Context(), killed, RestoreOptions{From: filepath.Join(o.DataDir, "backups", saved)}, noon)
	must(t, err)
	before := open(t, Options{DataDir: done.Old, KeyFile: filepath.Join(done.Old, "secret.key")})
	if got := all(t, before, h.business); len(got) != 3 {
		t.Fatal(len(got))
	}
	if got := all(t, open(t, killed), h.business); len(got) != 1 {
		t.Fatal(len(got))
	}
}

func TestRestoreOnAnotherComputer(t *testing.T) {
	t.Parallel()
	from, h, _ := made(t)
	file := filepath.Join(from.DataDir, "backups", saved)
	other := options(t)
	must(t, open(t, other).Close()) // it was started once, so it has a key of its own
	own, err := os.ReadFile(other.KeyFile)
	must(t, err)

	_, err = Restore(t.Context(), other, RestoreOptions{From: file}, noon)
	if err == nil || !strings.Contains(err.Error(), "--key") || !strings.Contains(err.Error(), "--new-key") {
		t.Fatal(err)
	}
	if now, _ := os.ReadFile(other.KeyFile); string(now) != string(own) {
		t.Fatal("a refused restore changed the key")
	}
	if old, _ := filepath.Glob(filepath.Join(other.DataDir, "before-restore-*")); len(old) > 0 {
		t.Fatal("a refused restore changed something")
	}

	done, err := Restore(t.Context(), other, RestoreOptions{From: file, KeyFile: from.KeyFile}, noon)
	must(t, err)
	if kept, _ := os.ReadFile(filepath.Join(done.Old, "secret.key")); string(kept) != string(own) {
		t.Fatal("the old key is gone")
	}
	if c, err := open(t, other).Credentials(t.Context(), h.number); err != nil || len(c) != 1 {
		t.Fatal(c, err)
	}
	if info, err := os.Stat(other.KeyFile); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal(info, err)
	}
}

func TestRestoreWithoutTheKey(t *testing.T) {
	t.Parallel()
	from, h, _ := made(t)
	o := options(t) // nothing there at all
	file := filepath.Join(from.DataDir, "backups", saved)
	if _, err := Restore(t.Context(), o, RestoreOptions{From: file}, noon); err == nil || !strings.Contains(err.Error(), "--new-key") {
		t.Fatal(err)
	}
	done, err := Restore(t.Context(), o, RestoreOptions{From: file, NewKey: true}, noon)
	must(t, err)
	if done.Old != "" {
		t.Fatal("there was nothing to keep")
	}
	if !done.Disconnected {
		t.Fatal("does not say that the phones are disconnected")
	}
	s := open(t, o)
	if got := all(t, s, h.business); len(got) != 1 {
		t.Fatal(got)
	}
	if c, _ := s.Credentials(t.Context(), h.number); len(c) != 0 {
		t.Fatal("a phone with an unreadable secret is still connected")
	}
	fresh, err := s.AddSender(t.Context(), h.business, h.number)
	must(t, err)
	if c, err := s.Credentials(t.Context(), h.number); err != nil || len(c) != 1 || c[0].Secret != fresh.Secret {
		t.Fatal("cannot connect it again", err)
	}
}

func TestRestoreRefusesWhatIsNotABackup(t *testing.T) {
	t.Parallel()
	o, h, _ := made(t)
	good := filepath.Join(o.DataDir, "backups", saved)
	whole, err := os.ReadFile(good)
	must(t, err)
	dir := t.TempDir()
	write := func(name string, b []byte) string {
		path := filepath.Join(dir, name)
		must(t, os.WriteFile(path, b, 0o600))
		return path
	}
	change := func(name, query string) string {
		path := write(name, whole)
		db, err := openFile(path)
		must(t, err)
		_, err = db.Exec(query)
		must(t, err)
		must(t, db.Close())
		return path
	}
	for path, want := range map[string]string{
		filepath.Join(dir, "none"):    "no such",
		"pesacast-2020-01-01-0300.db": "no such",
		write("text", []byte("not a database, but long enough to look like a file")): "damaged",
		write("cut", whole[:len(whole)/2]):                                           "damaged",
		write("empty", nil):                                                          "not a PesaCast backup",
		change("other", `DROP TABLE settings`):                                       "not a PesaCast backup",
	} {
		if _, err := Restore(t.Context(), o, RestoreOptions{From: path}, noon); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", filepath.Base(path), err)
		}
	}
	s := open(t, o)
	if _, err := Restore(t.Context(), o, RestoreOptions{From: saved}, noon); err == nil || !strings.Contains(err.Error(), "running") {
		t.Fatal(err)
	}
	if got := all(t, s, h.business); len(got) != 2 {
		t.Fatal("a refused restore changed something", got)
	}
}

// A backup of either database can be restored into either one, with everything in it.
func TestBackupsMoveBetweenDatabases(t *testing.T) {
	onEach(t, func(t *testing.T, from Options) {
		s := open(t, from)
		h := newShop(t, s)
		for i := range 3 { // more rows than go at once
			var many []Payment
			for j := range rowsAtOnce / 2 {
				many = append(many, pay("EXP"+strconv.Itoa(i)+"X"+strconv.Itoa(j)))
			}
			record(t, s, h, many...)
		}
		must(t, s.Heard(t.Context(), h.business, h.sender.ID, noon, true)) // a yes, beside the many that are no
		must(t, s.CheckIn(t.Context(), h.business, h.sender.ID, noon, true, PhoneState{Charging: true, Version: "0.16.0"}))
		must(t, s.SetLogo(t.Context(), h.business, []byte{0, 1, 0xff}))
		must(t, s.SetColor(t.Context(), h.business, "#b91c1c"))
		hook := addWebhook(t, s, h, everything)
		b, err := s.Backup(t.Context(), threeAM(29))
		must(t, err)
		if need, err := s.NeedsBackup(threeAM(29)); need || err != nil {
			t.Fatal(need, err)
		}
		want := all(t, s, h.business)

		onEach(t, func(t *testing.T, to Options) {
			// A server that is in use, with a key of its own.
			before := open(t, to)
			lost := newShop(t, before)
			file := filepath.Join(from.DataDir, backupsFolder, b.Name)
			if _, err := Restore(t.Context(), to, RestoreOptions{From: file, KeyFile: from.KeyFile}, noon); err == nil || !strings.Contains(err.Error(), "running") {
				t.Fatal(err)
			}
			must(t, before.Close())
			if _, err := Restore(t.Context(), to, RestoreOptions{From: file}, noon); err == nil || !strings.Contains(err.Error(), "--key") {
				t.Fatal(err)
			}
			done, err := Restore(t.Context(), to, RestoreOptions{From: file, KeyFile: from.KeyFile}, noon)
			must(t, err)
			if done.Old == "" || (done.OldSchema != "") != (to.DatabaseURL != "") {
				t.Fatal(done)
			}

			r := open(t, to)
			if got := all(t, r, h.business); !reflect.DeepEqual(got, want) {
				t.Fatal(len(got), len(want))
			}
			if c, err := r.Credentials(t.Context(), h.number); err != nil || len(c) != 1 || !c[0].MustSign {
				t.Fatal(c, err)
			}
			if png, err := r.Logo(t.Context(), h.business); err != nil || string(png) != "\x00\x01\xff" {
				t.Fatal(png, err)
			}
			if o := overview(t, r, h.business); o.Color != "#b91c1c" {
				t.Fatal(o)
			}
			if w, err := r.Webhook(t.Context(), h.business, hook); err != nil || w.Paused != PausedRestored {
				t.Fatal(w, err)
			}
			_, err = r.Business(t.Context(), lost.business)
			wantNotFound(t, err)
			record(t, r, h, pay("NEXT"))
			if done.OldSchema != "" {
				var kept int
				must(t, r.queryRow(t.Context(), `SELECT count(*) FROM `+done.OldSchema+`.businesses`).Scan(&kept))
				if kept != 1 {
					t.Fatal("what was there is gone")
				}
				var left int
				must(t, r.queryRow(t.Context(), `SELECT count(*) FROM pg_namespace WHERE nspname LIKE 'pesacast_restore%'`).Scan(&left))
				if left != 0 {
					t.Fatal("left something behind")
				}
			}
			must(t, r.Close())

			// The same backup again, now with the right key in its place.
			again, err := Restore(t.Context(), to, RestoreOptions{From: file}, noon.Add(time.Second))
			must(t, err)
			if to.DatabaseURL != "" && again.Old != "" {
				t.Fatal("an unchanged key needs no copy", again)
			}
		})
	})
}

func TestABackupThatFailsLeavesTheOthers(t *testing.T) {
	t.Parallel()
	o := options(t)
	s := open(t, o)
	_, err := s.Backup(t.Context(), threeAM(28))
	must(t, err)
	folder := filepath.Join(o.DataDir, "backups")
	must(t, os.Chmod(folder, 0o500))
	defer os.Chmod(folder, 0o700)
	if _, err := s.Backup(t.Context(), threeAM(29)); !errors.Is(err, fs.ErrPermission) {
		t.Skip("this user may write anywhere:", err)
	}
	if list, err := s.Backups(); err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
}

func TestChecksForUpdates(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		if on, err := s.ChecksForUpdates(t.Context()); !on || err != nil {
			t.Fatal(on, err)
		}
		for _, want := range []bool{false, true} {
			must(t, s.SetChecksForUpdates(t.Context(), want))
			if on, err := s.ChecksForUpdates(t.Context()); on != want || err != nil {
				t.Fatal(on, err)
			}
		}
	})
}

func TestPublicAddress(t *testing.T) {
	onEach(t, func(t *testing.T, o Options) {
		s := open(t, o)
		for _, want := range []string{"", "https://pay.example.co.ke", "https://new.example.co.ke"} {
			if want != "" {
				must(t, s.SetPublicAddress(t.Context(), want))
			}
			if got, err := s.PublicAddress(t.Context()); err != nil || got != want {
				t.Fatal(got, err)
			}
		}
	})
}

// Without this, whoever changes the database and forgets the restore sees all payments gone.
func TestEmptyDatabaseBesideAnEarlierOne(t *testing.T) {
	onEach(t, func(t *testing.T, one Options) {
		s := open(t, one)
		h := newShop(t, s)
		record(t, s, h, pay("OLD"))
		b, err := s.Backup(t.Context(), noon)
		must(t, err)
		must(t, s.Close())

		onEach(t, func(t *testing.T, other Options) {
			if (one.DatabaseURL == "") == (other.DatabaseURL == "") {
				t.Skip("the same database")
			}
			other.DataDir, other.KeyFile = one.DataDir, one.KeyFile
			for range 2 { // Docker starts it again and again
				if _, err := Open(t.Context(), other); err == nil || !strings.Contains(err.Error(), "database is empty, but") {
					t.Fatal(err)
				}
			}
			_, err := Restore(t.Context(), other, RestoreOptions{From: b.Name}, noon)
			must(t, err)
			if got := all(t, open(t, other), h.business); len(got) != 1 {
				t.Fatal(got)
			}
		})
	})
}
