package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"syscall"
	"time"

	"github.com/davidamunga/pesacast/server/internal/payment"
	"github.com/davidamunga/pesacast/server/internal/secret"
)

// Backups are whole copies of the database, one for each day, in the data folder. Each is an SQLite
// file, also with Postgres. They do not hold the key file. See ADR-0022 and ADR-0032.

var ErrNoSpace = errors.New("there is not enough free space for a backup")

const (
	backupsFolder = "backups"
	keepBackups   = 7
	backupHour    = 3 // in Kenya, when shops are closed
	backupTime    = "2006-01-02-1504"
	unfinished    = ".unfinished-"
)

var backupName = regexp.MustCompile(`^pesacast-(\d{4}-\d\d-\d\d-\d{4})\.db$`)

type Backup struct {
	Name string
	At   time.Time
	Size int64
}

// Backup makes a copy while payments keep arriving. It replaces an earlier one from the same day, and
// the oldest ones are deleted. ErrNoSpace means that a copy could have filled the disk, which would
// stop payments from being stored.
func (s *Store) Backup(ctx context.Context, now time.Time) (Backup, error) {
	s.backingUp.Lock()
	defer s.backingUp.Unlock()
	b, err := s.backUp(ctx, now)
	if ctx.Err() == nil { // or its caller left, which says nothing about backups
		s.problem.Store(&err)
	}
	return b, err
}

// BackupProblem is why the last backup failed, or nil. It is forgotten when the server stops.
func (s *Store) BackupProblem() error {
	if err := s.problem.Load(); err != nil {
		return *err
	}
	return nil
}

func (s *Store) backUp(ctx context.Context, now time.Time) (Backup, error) {
	folder := filepath.Join(s.dir, backupsFolder)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return Backup{}, err
	}
	s.deleteUnfinished(folder)
	if err := s.hasSpace(ctx, folder); err != nil {
		return Backup{}, err
	}
	// SQLite fills an empty file that is there already, so this one is readable by its owner only.
	f, err := os.CreateTemp(folder, unfinished)
	if err != nil {
		return Backup{}, err
	}
	f.Close()
	defer os.Remove(f.Name())
	if err := s.copyTo(ctx, f.Name()); err != nil {
		return Backup{}, err
	}
	b := Backup{Name: "pesacast-" + now.In(payment.Nairobi).Format(backupTime) + ".db"}
	b.At, _ = backupAt(b.Name)
	if b.Size, err = syncFile(f.Name()); err != nil {
		return Backup{}, err
	}
	if err := os.Rename(f.Name(), filepath.Join(folder, b.Name)); err != nil {
		return Backup{}, err
	}
	if _, err := syncFile(folder); err != nil {
		return Backup{}, err
	}
	return b, s.deleteOldBackups(folder, b)
}

func (s *Store) copyTo(ctx context.Context, to string) error {
	if s.postgres {
		if err := s.copyPostgres(ctx, to); err != nil {
			return err
		}
		return errors.Join(forgetCodes(ctx, to), checkDatabase(ctx, to))
	}
	db, err := openFile(filepath.Join(s.dir, databaseFile))
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, to); err != nil {
		return err
	}
	return errors.Join(forgetCodes(ctx, to), checkDatabase(ctx, to))
}

// forgetCodes takes the setup links out of a copy. They hold the token of a phone, end within minutes
// (ADR-0044), and a copy is kept for days.
func forgetCodes(ctx context.Context, path string) error {
	db, err := openFile(path)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	// The backup before an update is of the older tables.
	var there bool
	err = db.QueryRowContext(ctx, `SELECT COUNT(*) > 0 FROM sqlite_master WHERE type = 'table' AND name = 'connect_codes'`).Scan(&there)
	if err != nil || !there {
		return err
	}
	// Without secure_delete, what was deleted stays readable in the file.
	if _, err := db.ExecContext(ctx, `PRAGMA secure_delete = ON`); err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `DELETE FROM connect_codes`)
	return err
}

func openFile(path string) (*sql.DB, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	return sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path}).String()+"?_busy_timeout=5000")
}

var errDamaged = errors.New("the database file is damaged")

func checkDatabase(ctx context.Context, path string) error {
	db, err := openFile(path)
	if err != nil {
		return err
	}
	defer db.Close()
	var answer string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check(1)`).Scan(&answer); err != nil {
		return err
	}
	if answer != "ok" {
		return errDamaged
	}
	return nil
}

// hasSpace wants room for the copy, and as much again for the payments that follow.
func (s *Store) hasSpace(ctx context.Context, folder string) error {
	var size int64
	query := `SELECT page_count * page_size FROM pragma_page_count(), pragma_page_size()`
	if s.postgres {
		query = `SELECT CAST(COALESCE(SUM(pg_total_relation_size(c.oid)), 0) AS BIGINT) FROM pg_class c
			JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = current_schema() AND c.relkind = 'r'`
	}
	if err := s.queryRow(ctx, query).Scan(&size); err != nil {
		return err
	}
	var disk syscall.Statfs_t
	if err := syscall.Statfs(folder, &disk); err != nil {
		return err
	}
	if uint64(disk.Bavail)*uint64(disk.Bsize) < 2*uint64(size) {
		return ErrNoSpace
	}
	return nil
}

// deleteUnfinished removes what a stopped server left. A recent one can belong to a command that is
// making a backup right now.
func (s *Store) deleteUnfinished(folder string) {
	left, _ := filepath.Glob(filepath.Join(folder, unfinished+"*"))
	for _, path := range left {
		if at, err := os.Stat(path); err == nil && time.Since(at.ModTime()) > time.Hour {
			os.Remove(path)
		}
	}
}

func (s *Store) deleteOldBackups(folder string, latest Backup) error {
	all, err := s.Backups()
	if err != nil {
		return err
	}
	kept := 0
	for _, b := range all {
		sameDay := b.Name != latest.Name && b.At.Format(time.DateOnly) == latest.At.Format(time.DateOnly)
		if !sameDay && kept < keepBackups {
			kept++
			continue
		}
		if err := os.Remove(filepath.Join(folder, b.Name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func backupAt(name string) (time.Time, bool) {
	m := backupName.FindStringSubmatch(name)
	if m == nil {
		return time.Time{}, false
	}
	at, err := time.ParseInLocation(backupTime, m[1], payment.Nairobi)
	return at, err == nil
}

// Backups are the ones that are kept, newest first.
func (s *Store) Backups() ([]Backup, error) {
	files, err := os.ReadDir(filepath.Join(s.dir, backupsFolder))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var all []Backup
	for _, f := range files {
		at, ok := backupAt(f.Name())
		if !ok {
			continue
		}
		info, err := f.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue // replaced a moment ago
		}
		if err != nil {
			return nil, err
		}
		all = append(all, Backup{f.Name(), at, info.Size()})
	}
	slices.SortFunc(all, func(a, b Backup) int { return b.At.Compare(a.At) })
	return all, nil
}

// OpenBackup opens one to be read. The name can come from anyone.
func (s *Store) OpenBackup(name string) (*os.File, error) {
	if _, ok := backupAt(name); !ok {
		return nil, ErrNotFound
	}
	f, err := os.Open(filepath.Join(s.dir, backupsFolder, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	return f, err
}

// NeedsBackup says whether the last 3 AM has passed without one. A computer that was off at that hour
// makes it when it is on again.
func (s *Store) NeedsBackup(now time.Time) (bool, error) {
	all, err := s.Backups()
	if err != nil {
		return false, err
	}
	now = now.In(payment.Nairobi)
	y, m, d := now.Date()
	due := time.Date(y, m, d, backupHour, 0, 0, 0, payment.Nairobi)
	if now.Before(due) {
		due = due.AddDate(0, 0, -1)
	}
	return len(all) == 0 || all[0].At.Before(due), nil
}

type RestoreOptions struct {
	From    string // a backup file, or the name of one that the server keeps
	KeyFile string // the key that belongs to it. Empty for the server's own
	NewKey  bool   // that key is lost: make another, and disconnect every phone
}

type Restored struct {
	Old          string // the folder that now holds what was replaced, or empty
	OldSchema    string // the same in Postgres. Old then holds only the key
	Disconnected bool   // the phones have to be connected again
	KeysRemoved  bool   // there were API keys, which have to be made again
}

// Restore puts a backup in the place of the database. The server must not be running. Everything is
// made ready and checked in a folder of its own first, so a backup that does not work changes nothing.
func Restore(ctx context.Context, o Options, r RestoreOptions, now time.Time) (done Restored, err error) {
	if err := os.MkdirAll(o.DataDir, 0o700); err != nil {
		return done, fmt.Errorf("could not make the data folder: %w", err)
	}
	lock, inUse, err := lockFolder(o.DataDir)
	if err != nil {
		return done, err
	}
	defer lock.Close()
	if inUse {
		return done, errors.New("the server is running. Stop it first")
	}
	var postgres *Store
	if o.DatabaseURL != "" {
		postgres = &Store{}
		defer postgres.release()
		if err := postgres.openPostgres(o.DatabaseURL); err != nil {
			return done, err
		}
		// Keeps the lock until the end, so that no server starts meanwhile.
		if err := postgres.connect(ctx); errors.Is(err, ErrInUse) {
			return done, errors.New("the server is running. Stop it first")
		} else if err != nil {
			return done, fmt.Errorf("could not connect to the database: %w", err)
		}
	}
	from := r.From
	if _, err := os.Stat(from); err != nil {
		if _, ok := backupAt(from); ok {
			from = filepath.Join(o.DataDir, backupsFolder, from)
		}
		if _, err := os.Stat(from); err != nil {
			return done, errors.New("there is no such backup file")
		}
	}

	ready, err := os.MkdirTemp(o.DataDir, ".restore-")
	if err != nil {
		return done, err
	}
	defer os.RemoveAll(ready)
	newDatabase, newKey := filepath.Join(ready, databaseFile), filepath.Join(ready, "secret.key")
	if err := copyFile(from, newDatabase); err != nil {
		return done, fmt.Errorf("could not copy the backup: %w", err)
	}
	if err := checkBackup(ctx, newDatabase); err != nil {
		return done, err
	}
	if r.NewKey {
		done.Disconnected = true
		if err := forgetKey(ctx, newDatabase, now); err != nil {
			return done, err
		}
	} else {
		key := r.KeyFile
		if key == "" {
			key = o.KeyFile
		}
		if err := copyFile(key, newKey); err != nil {
			return done, fmt.Errorf("could not read the key file %s: %w. If it is lost, add --new-key", key, err)
		}
		if err := fits(ctx, newDatabase, newKey); err != nil {
			return done, fmt.Errorf("the key file %s does not belong to this backup. Give the right one with --key. If it is lost, add --new-key", key)
		}
	}
	// Opening it updates its tables, and makes the new key.
	s, err := Open(ctx, Options{DataDir: ready, KeyFile: newKey})
	if err != nil {
		return done, err
	}
	err = s.write(ctx, func(t tx) error {
		// Someone who was signed out since then must not be signed in again.
		err := errors.Join(t.exec(`DELETE FROM sessions`), t.exec(`DELETE FROM links`), t.exec(`DELETE FROM invites`),
			t.exec(`DELETE FROM connect_codes`))
		// Nothing is sent until someone says so: this can be a copy beside the real server.
		err = errors.Join(err, t.exec(`UPDATE webhooks SET paused = ?`, PausedRestored), t.exec(`UPDATE providers SET paused = ?`, PausedRestored),
			t.exec(`UPDATE alerts SET paused = ?`, PausedRestored), t.exec(`DELETE FROM alert_notes`),
			t.exec(`UPDATE alert_messages SET state = ?, problem = ?, address = '', text = '' WHERE state = ?`, Failed, ProblemChanged, Waiting))
		if r.NewKey {
			// All that is in them is sealed.
			err = errors.Join(err, t.exec(`DELETE FROM providers`))
			err = errors.Join(err, t.exec(`UPDATE webhooks SET sealed_secret = ''`))
			// Nobody's code would work any more, and they could not turn it off.
			err = errors.Join(err, t.exec(`DELETE FROM two_step`), t.exec(`DELETE FROM recovery_codes`))
		}
		err = errors.Join(err, t.noteServer(didRestore, ""))
		// A script may have read further than the backup goes, and asks for what came after that. Going
		// on from the time gives numbers above every one that was used, also by an earlier restore of
		// the same backup: no business gets a payment every second.
		err = errors.Join(err, t.exec(`UPDATE businesses SET last_seq = ? WHERE last_seq < ?`, now.Unix(), now.Unix()))
		// A key that was removed since then, perhaps because it leaked, must not work again.
		var keys int
		failed := t.queryRow(`SELECT count(*) FROM subscribers WHERE kind = ?`, kindKey).Scan(&keys)
		done.KeysRemoved = keys > 0
		return errors.Join(err, failed,
			t.exec(`DELETE FROM subscriber_numbers WHERE subscriber_id IN (SELECT id FROM subscribers WHERE kind = ?)`, kindKey),
			t.exec(`DELETE FROM subscribers WHERE kind = ?`, kindKey))
	})
	if err := errors.Join(err, s.Close()); err != nil {
		return done, err
	}
	if _, err := os.Stat(newDatabase + "-wal"); !errors.Is(err, fs.ErrNotExist) {
		return done, errors.New("the restored database could not be closed properly")
	}
	return done, replace(ctx, o, postgres, newDatabase, newKey, now, &done)
}

// replace is the only part of a restore that touches what was there. Nothing is deleted.
func replace(ctx context.Context, o Options, postgres *Store, newDatabase, newKey string, now time.Time, done *Restored) error {
	owner, err := os.Stat(o.DataDir)
	if err != nil {
		return err
	}
	current := filepath.Join(o.DataDir, databaseFile)
	old := filepath.Join(o.DataDir, "before-restore-"+now.In(payment.Nairobi).Format("2006-01-02-150405"))
	if err := os.Mkdir(old, 0o700); err != nil {
		return err
	}
	done.Old = old
	oldKey := filepath.Join(old, "secret.key")
	hadKey := true
	if err := copyFile(o.KeyFile, oldKey); errors.Is(err, fs.ErrNotExist) {
		hadKey = false
		os.Remove(oldKey)
	} else if err != nil {
		return err
	}
	// The key comes first: it can be in a place where we may not write.
	same := false
	if hadKey {
		a, errA := os.ReadFile(oldKey)
		b, errB := os.ReadFile(newKey)
		same = errA == nil && errB == nil && string(a) == string(b)
	}
	if !same {
		beside := o.KeyFile + ".new"
		defer os.Remove(beside)
		if err := errors.Join(copyFile(newKey, beside), sameOwner(beside, owner), os.Rename(beside, o.KeyFile)); err != nil {
			return fmt.Errorf("could not replace the key file: %w", err)
		}
		if _, err := syncFile(filepath.Dir(o.KeyFile)); err != nil {
			return err
		}
	}
	if postgres != nil {
		old, err := postgres.intoPostgres(ctx, o.DatabaseURL, newDatabase, now.In(payment.Nairobi).Format("20060102_150405"))
		if err != nil {
			// Nothing changed there, so its key goes back.
			if hadKey {
				return errors.Join(err, copyFile(oldKey, o.KeyFile))
			}
			return errors.Join(err, os.Remove(o.KeyFile))
		}
		done.OldSchema = old
		if same {
			os.Remove(oldKey) // it is still in its place
		}
		if os.Remove(filepath.Dir(oldKey)) == nil {
			done.Old = ""
			return nil
		}
		return errors.Join(sameOwner(done.Old, owner), sameOwner(oldKey, owner))
	}
	// Puts the last changes in the main file. If it is too damaged for that, its parts move as they are.
	if _, err := os.Stat(current); err == nil {
		if db, err := openFile(current); err == nil {
			db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
			db.Close()
		}
	}
	for _, part := range []string{"-wal", "-shm", ""} {
		if err := os.Rename(current+part, filepath.Join(old, databaseFile+part)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if err := os.Rename(newDatabase, current); err != nil {
		return err
	}
	// Run by root, as with sudo, the server itself could not open them otherwise.
	left, _ := filepath.Glob(filepath.Join(old, "*"))
	for _, path := range append(left, old, current, filepath.Join(o.DataDir, lockName)) {
		if err := sameOwner(path, owner); err != nil {
			return err
		}
	}
	if os.Remove(old) == nil { // it was empty: a computer that had no PesaCast yet
		done.Old = ""
	}
	_, err = syncFile(o.DataDir)
	return err
}

func sameOwner(path string, as os.FileInfo) error {
	owner, ok := as.Sys().(*syscall.Stat_t)
	if os.Geteuid() != 0 || !ok {
		return nil
	}
	return os.Chown(path, int(owner.Uid), int(owner.Gid))
}

func checkBackup(ctx context.Context, path string) error {
	err := checkDatabase(ctx, path)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return errors.New("this file is damaged, or is not a database")
	}
	db, err := openFile(path)
	if err != nil {
		return err
	}
	defer db.Close()
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM settings WHERE name = ?`, keyCheck).Scan(&n); err != nil || n != 1 {
		return errors.New("this file is not a PesaCast backup")
	}
	return nil
}

func fits(ctx context.Context, database, keyFile string) error {
	key, err := secret.Load(keyFile)
	if err != nil {
		return err
	}
	db, err := openFile(database)
	if err != nil {
		return err
	}
	defer db.Close()
	var sealed string
	if err := db.QueryRowContext(ctx, `SELECT value FROM settings WHERE name = ?`, keyCheck).Scan(&sealed); err != nil {
		return err
	}
	_, err = key.Open(keyCheck, sealed)
	return err
}

// forgetKey makes the database accept a new key. The phones' secrets cannot be read without the old
// one, so the phones are disconnected.
func forgetKey(ctx context.Context, database string, now time.Time) error {
	db, err := openFile(database)
	if err != nil {
		return err
	}
	defer db.Close()
	t, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer t.Rollback()
	if _, err := t.ExecContext(ctx, `UPDATE senders SET revoked_at = ? WHERE revoked_at IS NULL`, now.UnixMilli()); err != nil {
		return err
	}
	if _, err := t.ExecContext(ctx, `DELETE FROM settings WHERE name = ?`, keyCheck); err != nil {
		return err
	}
	return t.Commit()
}

// copyFile makes a file that only its owner can read, and returns once it is safely on disk.
func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Sync(), out.Close())
}

// syncFile makes sure that a file, or the names in a folder, are safely on disk.
func syncFile(path string) (size int64, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if err := f.Sync(); err != nil && !(info.IsDir() && errors.Is(err, fs.ErrInvalid)) {
		return 0, err
	}
	return info.Size(), nil
}
