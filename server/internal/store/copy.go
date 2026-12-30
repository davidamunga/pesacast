package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Both databases have the same tables, so everything can move from one to the other. A backup of
// Postgres is an SQLite file like any other, and either kind of server can be restored from it.
// See ADR-0032.

const versions = "goose_db_version" // where the migrations keep what they did

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

type table struct {
	name    string
	columns []string
	yesNo   map[string]bool // columns that are BOOLEAN on Postgres, and 0 or 1 in SQLite
}

func texts(ctx context.Context, q querier, query string, args ...any) ([]string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		all = append(all, s)
	}
	return all, rows.Err()
}

// tablesOf lists the tables of an SQLite database in the order they were made. A table comes after
// those that it refers to.
func tablesOf(ctx context.Context, q querier) ([]table, error) {
	names, err := texts(ctx, q, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite\_%' ESCAPE '\' AND name <> ? ORDER BY rowid`, versions)
	if err != nil {
		return nil, err
	}
	all := make([]table, len(names))
	for i, name := range names {
		columns, err := texts(ctx, q, `SELECT name FROM pragma_table_info(?)`, name)
		if err != nil {
			return nil, err
		}
		all[i] = table{name: name, columns: columns}
	}
	return all, nil
}

const (
	rowsAtOnce   = 500
	valuesAtOnce = 30_000 // SQLite and Postgres both take a few more
)

// copyRows puts every row of a table in the same table of another database.
func (c table) copyRows(ctx context.Context, from querier, to *sql.Tx, toPostgres bool) error {
	names := strings.Join(c.columns, ", ") // from our own migrations
	rows, err := from.QueryContext(ctx, `SELECT `+names+` FROM `+c.name)
	if err != nil {
		return err
	}
	defer rows.Close()
	width := len(c.columns)
	most := min(rowsAtOnce, valuesAtOnce/width)
	var values []any
	flush := func() error {
		if len(values) == 0 {
			return nil
		}
		row := "(" + strings.TrimSuffix(strings.Repeat("?, ", width), ", ") + ")"
		insert := `INSERT INTO ` + c.name + ` (` + names + `) VALUES ` + strings.TrimSuffix(strings.Repeat(row+", ", len(values)/width), ", ")
		_, err := to.ExecContext(ctx, (&Store{postgres: toPostgres}).bind(insert), values...)
		values = values[:0]
		return err
	}
	for rows.Next() {
		row, into := make([]any, width), make([]any, width)
		for i := range row {
			into[i] = &row[i]
		}
		if err := rows.Scan(into...); err != nil {
			return err
		}
		if toPostgres {
			for i, column := range c.columns {
				if n, ok := row[i].(int64); ok && c.yesNo[column] {
					row[i] = n != 0
				}
			}
		}
		if values = append(values, row...); len(values) == most*width {
			if err := flush(); err != nil {
				return fmt.Errorf("could not copy the table %s: %w", c.name, err)
			}
		}
	}
	if err := errors.Join(rows.Err(), flush()); err != nil {
		return fmt.Errorf("could not copy the table %s: %w", c.name, err)
	}
	return nil
}

func migrator(db *sql.DB, postgres bool) (*goose.Provider, error) {
	dialect, folder := goose.DialectSQLite3, "migrations/sqlite"
	if postgres {
		dialect, folder = goose.DialectPostgres, "migrations/postgres"
	}
	files, err := fs.Sub(migrations, folder)
	if err != nil {
		return nil, err
	}
	return goose.NewProvider(dialect, db, files, goose.WithDisableGlobalRegistry(true))
}

// copyPostgres fills an empty file with everything that is in Postgres at one moment, while
// payments keep arriving.
func (s *Store) copyPostgres(ctx context.Context, path string) error {
	db, err := openFile(path)
	if err != nil {
		return err
	}
	defer db.Close()
	all, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return err
	}
	defer all.Rollback()
	// Its tables can still be from before an update, which makes a backup first.
	var version int64
	if err := all.QueryRowContext(ctx, `SELECT MAX(version_id) FROM `+versions).Scan(&version); err != nil {
		return err
	}
	m, err := migrator(db, false)
	if err != nil {
		return err
	}
	if _, err := m.UpTo(ctx, version); err != nil {
		return err
	}
	tables, err := tablesOf(ctx, db)
	if err != nil {
		return err
	}
	t, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer t.Rollback()
	for _, c := range tables {
		if err := c.copyRows(ctx, all, t, false); err != nil {
			return err
		}
	}
	return t.Commit()
}

// intoPostgres puts an SQLite database, which has all of its migrations, in the place of the one in
// Postgres. It is built beside it, and they change places at once. What was there moves to a schema
// of its own, whose name it returns: it is empty if there was nothing.
func (s *Store) intoPostgres(ctx context.Context, address, path, stamp string) (old string, err error) {
	from, err := openFile(path)
	if err != nil {
		return "", err
	}
	defer from.Close()
	tables, err := tablesOf(ctx, from)
	if err != nil {
		return "", err
	}

	var home string
	if err := s.queryRow(ctx, `SELECT current_schema()`).Scan(&home); err != nil {
		return "", err
	}
	building := "pesacast_restore_" + strings.ToLower(rand.Text())
	if _, err := s.db.ExecContext(ctx, `CREATE SCHEMA `+building); err != nil {
		return "", fmt.Errorf("could not make room beside the database. Its user must be allowed to create schemas: %w", err)
	}
	// Ours, and empty again if all went well.
	defer s.db.ExecContext(context.WithoutCancel(ctx), `DROP SCHEMA IF EXISTS `+building+` CASCADE`)

	cfg, err := pgx.ParseConfig(address)
	if err != nil {
		return "", errors.New("PESACAST_DATABASE_URL is not a Postgres address")
	}
	cfg.RuntimeParams["search_path"] = building
	beside := stdlib.OpenDB(*cfg)
	defer beside.Close()
	m, err := migrator(beside, true)
	if err != nil {
		return "", err
	}
	if _, err := m.Up(ctx); err != nil {
		return "", err
	}
	if err := fill(ctx, from, beside, tables); err != nil {
		return "", err
	}

	t, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer t.Rollback()
	names := []string{versions}
	for _, c := range tables {
		names = append(names, c.name)
	}
	there, err := texts(ctx, t, `SELECT tablename FROM pg_tables WHERE schemaname = $1`, home)
	if err != nil {
		return "", err
	}
	is := map[string]bool{}
	for _, name := range there {
		is[name] = true
	}
	quoted := pgx.Identifier{home}.Sanitize()
	for _, name := range names {
		if is[name] {
			if old == "" {
				old = "before_restore_" + stamp
				if _, err := t.ExecContext(ctx, `CREATE SCHEMA `+old); err != nil {
					return "", err
				}
			}
			if _, err := t.ExecContext(ctx, `ALTER TABLE `+quoted+`.`+name+` SET SCHEMA `+old); err != nil {
				return "", err
			}
		}
		if _, err := t.ExecContext(ctx, `ALTER TABLE `+building+`.`+name+` SET SCHEMA `+quoted); err != nil {
			return "", err
		}
	}
	return old, t.Commit()
}

func fill(ctx context.Context, from, to *sql.DB, tables []table) error {
	t, err := to.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer t.Rollback()
	for _, c := range tables {
		yesNo, err := texts(ctx, t, `SELECT column_name FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = $1 AND data_type = 'boolean'`, c.name)
		if err != nil {
			return err
		}
		c.yesNo = map[string]bool{}
		for _, column := range yesNo {
			c.yesNo[column] = true
		}
		if err := c.copyRows(ctx, from, t, true); err != nil {
			return err
		}
	}
	return t.Commit()
}
