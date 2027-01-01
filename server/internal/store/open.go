// Package store holds all of the server's SQL. Nothing else touches the database.
//
// SQLite and Postgres run the same queries; only the migrations are written twice. Every method that
// reads or changes one business's data takes its [BusinessID], and answers about another business as
// if it did not exist.
package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"github.com/davidamunga/pesacast/server/internal/secret"
)

//go:embed migrations
var migrations embed.FS

var (
	// ErrNotFound is also the answer for something that belongs to another business.
	ErrNotFound = errors.New("not found")
	ErrClosed   = errors.New("the store is closed")
	ErrInUse    = errors.New("another PesaCast server is already using this database")
)

type Options struct {
	DataDir     string // made if missing
	DatabaseURL string // postgres://…, or empty for SQLite in DataDir
	KeyFile     string // made if missing and the database is new

	// Visit is for a short command. If a server is using the database, the command works beside it:
	// it can add things, but it cannot store payments or change the tables.
	Visit bool
}

type Store struct {
	db        *sql.DB // for reading, and on Postgres for the writer's connection too
	writeDB   *sql.DB
	postgres  bool
	lockFile  *os.File
	key       *secret.Key
	visiting  bool // beside a running server, without the lock
	watching  watchers
	outbox    chan struct{} // see Outbox
	alertWork chan struct{} // see AlertWork

	dir       string // the data folder
	backingUp sync.Mutex
	problem   atomic.Pointer[error] // of the last backup

	conn *sql.Conn // used only by the writer, once it runs
	jobs chan job
	quit chan struct{}
	done chan struct{}
}

// Open connects, makes sure no other server uses the database, brings its tables up to date and
// checks that the key belongs to it.
func Open(ctx context.Context, o Options) (_ *Store, err error) {
	if err := os.MkdirAll(o.DataDir, 0o700); err != nil {
		return nil, fmt.Errorf("could not make the data folder: %w", err)
	}
	s := &Store{dir: o.DataDir, outbox: make(chan struct{}, 1), alertWork: make(chan struct{}, 1), jobs: make(chan job), quit: make(chan struct{}), done: make(chan struct{})}
	defer func() {
		if err != nil {
			s.release()
		}
	}()
	if o.DatabaseURL == "" {
		err = s.openSQLite(o.DataDir, o.Visit)
	} else {
		err = s.openPostgres(o.DatabaseURL)
	}
	if err != nil {
		return nil, err
	}
	// Taken before the migrations, so two servers never run them at once.
	err = s.connect(ctx)
	if o.Visit && errors.Is(err, ErrInUse) {
		s.visiting = true
		err = s.connect(ctx)
	}
	if err != nil {
		if errors.Is(err, ErrInUse) {
			return nil, err
		}
		return nil, fmt.Errorf("could not connect to the database: %w", err)
	}
	if err := s.migrate(ctx); err != nil {
		return nil, fmt.Errorf("could not update the database's tables: %w", err)
	}
	go s.writer()
	if err := s.checkKey(ctx, o.KeyFile); err != nil {
		s.stopWriter()
		return nil, err
	}
	return s, nil
}

// FlushDisk makes macOS write to the disk itself at each commit, as other systems do without being asked.
// Only tests change it: it is slow, and they make hundreds of databases.
var FlushDisk = true

func (s *Store) openSQLite(dir string, visit bool) error {
	lock, inUse, err := lockFolder(dir)
	if err != nil {
		return err
	}
	s.lockFile = lock
	if inUse && !visit {
		return ErrInUse
	}
	s.visiting = inUse

	path, err := filepath.Abs(filepath.Join(dir, databaseFile))
	if err != nil {
		return err
	}
	// Made here so that only its owner can read it. SQLite gives its other files the same rights.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("could not open the database file: %w", err)
	}
	f.Close()

	address := (&url.URL{Scheme: "file", Path: path}).String() + "?_busy_timeout=5000&_foreign_keys=on"
	// FULL, because the phone deletes its copy once we answer: a power cut must not undo a commit.
	// fullfsync makes macOS do the same; other systems ignore it.
	settings := "&_txlock=immediate&_journal_mode=WAL&_synchronous=FULL"
	if FlushDisk {
		settings += "&_pragma=fullfsync(1)&_pragma=checkpoint_fullfsync(1)"
	}
	s.writeDB, err = sql.Open("sqlite", address+settings)
	if err != nil {
		return err
	}
	s.writeDB.SetMaxOpenConns(1)
	s.db, err = sql.Open("sqlite", address+"&_query_only=on")
	if err != nil {
		return err
	}
	s.db.SetMaxOpenConns(8)
	return nil
}

const (
	databaseFile = "pesacast.db"
	lockName     = "pesacast.lock"
)

// lockFolder is unlocked by closing the file. inUse means that another program has the lock.
func lockFolder(dir string) (f *os.File, inUse bool, err error) {
	f, err = os.OpenFile(filepath.Join(dir, lockName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, false, fmt.Errorf("could not write in the data folder: %w", err)
	}
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil && !errors.Is(err, syscall.EWOULDBLOCK) {
		f.Close()
		return nil, false, fmt.Errorf("could not lock the data folder: %w", err)
	}
	return f, err != nil, nil
}

func (s *Store) openPostgres(address string) error {
	cfg, err := pgx.ParseConfig(address)
	if err != nil {
		// The library's message can include parts of the address.
		return errors.New("PESACAST_DATABASE_URL is not a Postgres address")
	}
	s.postgres = true
	s.db = stdlib.OpenDB(*cfg)
	s.db.SetMaxOpenConns(10)
	s.writeDB = s.db
	return nil
}

// Any number that other programs sharing the database are unlikely to use.
const lockID = 7_239_227_822

// connect gives the writer its connection. On Postgres the lock that keeps a second server out
// belongs to this same connection: if it breaks, nothing more is written until a new one has the lock.
func (s *Store) connect(ctx context.Context) error {
	conn, err := s.writeDB.Conn(ctx)
	if err != nil {
		return err
	}
	s.conn = conn
	if !s.postgres {
		return nil
	}
	ours := s.visiting
	if ours {
		// The lock stays with the server.
	} else if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock($1)`, int64(lockID)).Scan(&ours); err != nil {
		s.disconnect()
		return err
	}
	if !ours {
		s.disconnect()
		return ErrInUse
	}
	// Some hosts turn this off for speed. See synchronous=FULL above.
	if _, err := conn.ExecContext(ctx, `SELECT set_config('synchronous_commit', 'on', false)
		WHERE current_setting('synchronous_commit') = 'off'`); err != nil {
		s.disconnect()
		return err
	}
	return nil
}

// disconnect really closes the connection. Back in the pool it would keep holding the lock.
func (s *Store) disconnect() {
	if s.conn != nil {
		s.conn.Raw(func(any) error { return driver.ErrBadConn })
		s.conn.Close()
		s.conn = nil
	}
}

func (s *Store) migrate(ctx context.Context) error {
	if !s.postgres {
		// SQLite's one writing connection is needed for this; the file lock stays.
		s.disconnect()
	}
	p, err := migrator(s.writeDB, s.postgres)
	if err != nil {
		return err
	}
	version, err := p.GetDBVersion(ctx)
	if err != nil {
		return err
	}
	pending, err := p.HasPending(ctx)
	if err != nil {
		return err
	}
	if s.visiting {
		if pending {
			return errors.New("the running server is an older version. Restart it with this version first")
		}
	} else if pending {
		if version > 0 {
			// If it cannot be made the update goes on: it only adds to the tables, and a server that does
			// not start receives nothing. Settings shows the problem.
			s.Backup(ctx, time.Now())
		}
		if _, err := p.Up(ctx); err != nil {
			return err
		}
	}
	if s.conn == nil {
		return s.connect(ctx)
	}
	return nil
}

const (
	keyCheck = "key_check"
	moveThem = "To move your payments, see https://pesacast.com/docs/server-database#change-the-database. To start with nothing, move that away first"
)

// checkKey refuses a missing or wrong key. A new key is made only for a database that never had one.
func (s *Store) checkKey(ctx context.Context, path string) error {
	var sealed string
	err := s.queryRow(ctx, `SELECT value FROM settings WHERE name = ?`, keyCheck).Scan(&sealed)
	isNew := errors.Is(err, sql.ErrNoRows)
	if err != nil && !isNew {
		return err
	}
	if old := filepath.Join(s.dir, databaseFile); isNew && s.postgres {
		// Somebody changed the database and left out the restore. Starting would look like losing it all.
		if _, err := os.Stat(old); err == nil {
			return fmt.Errorf("the Postgres database is empty, but this server has payments in %s. "+moveThem, old)
		}
	}
	if isNew && !s.postgres {
		// The same the other way round. A new server has no backups yet.
		if all, err := s.Backups(); err != nil {
			return err
		} else if len(all) > 0 {
			return fmt.Errorf("the SQLite database is empty, but this server has backups in %s. "+moveThem, filepath.Join(s.dir, backupsFolder))
		}
	}
	s.key, err = secret.Load(path)
	switch missing := errors.Is(err, fs.ErrNotExist); {
	case missing && !isNew:
		return fmt.Errorf("the key file %s is missing. Put back your copy of it: without it, the phones' secrets in the database cannot be read", path)
	case missing:
		if s.key, err = secret.Create(path); err != nil {
			return fmt.Errorf("could not make the key file: %w", err)
		}
	case err != nil:
		return fmt.Errorf("could not read the key file: %w", err)
	}
	if isNew {
		return s.write(ctx, func(t tx) error {
			return t.exec(`INSERT INTO settings (name, value) VALUES (?, ?)`, keyCheck, s.key.Seal(keyCheck, "ok"))
		})
	}
	if _, err := s.key.Open(keyCheck, sealed); err != nil {
		return fmt.Errorf("the key file %s belongs to another database. Put back the one that was made with this database", path)
	}
	return nil
}

const publicAddress = "public_address"

// PublicAddress is where phones reach the server, as an owner entered it, or empty.
func (s *Store) PublicAddress(ctx context.Context) (address string, err error) {
	err = s.queryRow(ctx, `SELECT value FROM settings WHERE name = ?`, publicAddress).Scan(&address)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return address, err
}

func (s *Store) SetPublicAddress(ctx context.Context, address string) error {
	return s.write(ctx, func(t tx) error {
		if err := t.exec(`INSERT INTO settings (name, value) VALUES (?, ?)
			ON CONFLICT (name) DO UPDATE SET value = excluded.value`, publicAddress, address); err != nil {
			return err
		}
		return t.noteServer(didChangeAddress, address)
	})
}

const updateCheck = "update_check"

// ChecksForUpdates is whether the server looks for newer versions by itself. It does, until an owner
// turns it off.
func (s *Store) ChecksForUpdates(ctx context.Context) (bool, error) {
	var value string
	err := s.queryRow(ctx, `SELECT value FROM settings WHERE name = ?`, updateCheck).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	return value != "off", err
}

func (s *Store) SetChecksForUpdates(ctx context.Context, on bool) error {
	value, action := "off", didTurnUpdatesOff
	if on {
		value, action = "on", didTurnUpdatesOn
	}
	return s.write(ctx, func(t tx) error {
		if err := t.exec(`INSERT INTO settings (name, value) VALUES (?, ?)
			ON CONFLICT (name) DO UPDATE SET value = excluded.value`, updateCheck, value); err != nil {
			return err
		}
		return t.noteServer(action, "")
	})
}

// Kind is sqlite or postgres.
func (s *Store) Kind() string {
	if s.postgres {
		return "postgres"
	}
	return "sqlite"
}

// Ping says whether the database answers.
func (s *Store) Ping(ctx context.Context) error {
	var one int
	return s.queryRow(ctx, `SELECT 1`).Scan(&one)
}

// Close finishes the write in progress and lets go of the database.
func (s *Store) Close() error {
	s.stopWriter()
	return s.release()
}

func (s *Store) release() error {
	if s.postgres && s.conn != nil && !s.visiting {
		// Postgres takes a moment to notice that we left, and whoever is next should not have to wait.
		ctx, stop := context.WithTimeout(context.Background(), time.Second)
		s.conn.ExecContext(ctx, `SELECT pg_advisory_unlock($1)`, int64(lockID))
		stop()
	}
	s.disconnect()
	var errs []error
	if s.db != nil {
		errs = append(errs, s.db.Close())
	}
	if s.writeDB != nil && s.writeDB != s.db {
		errs = append(errs, s.writeDB.Close())
	}
	if s.lockFile != nil {
		errs = append(errs, s.lockFile.Close()) // also unlocks it
	}
	return errors.Join(errs...)
}

// bind turns ? into the $1, $2 that Postgres wants. No query here has a ? inside quotes.
func (s *Store) bind(query string) string {
	if !s.postgres {
		return query
	}
	var b strings.Builder
	n := 0
	for part := range strings.SplitSeq(query, "?") {
		if n > 0 {
			b.WriteString("$" + strconv.Itoa(n))
		}
		b.WriteString(part)
		n++
	}
	return b.String()
}

func (s *Store) queryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return s.db.QueryRowContext(ctx, s.bind(query), args...)
}

// list runs a query and reads every row with scan.
func list[T any](ctx context.Context, s *Store, scan func(scanner) (T, error), query string, args ...any) ([]T, error) {
	rows, err := s.db.QueryContext(ctx, s.bind(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type scanner interface{ Scan(...any) error }
