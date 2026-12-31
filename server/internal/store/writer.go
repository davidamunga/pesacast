package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// All changes go through one goroutine. It puts everything that is waiting into one commit, and
// answers each caller only after that commit. On a slow disk this is what keeps answers under the
// 10 seconds a phone waits (docs/plans/server-build.md, "SQLite").

const (
	maxGroup     = 500
	writeTimeout = 20 * time.Second
)

type job struct {
	ctx    context.Context
	do     func(tx) error
	result chan error
}

// tx is one caller's part of a group.
type tx struct {
	ctx context.Context
	s   *Store
	tx  *sql.Tx
	by  Person // who asked for it, or empty
}

func (t tx) exec(query string, args ...any) error {
	_, err := t.tx.ExecContext(t.ctx, t.s.bind(query), args...)
	return err
}

func (t tx) queryRow(query string, args ...any) *sql.Row {
	return t.tx.QueryRowContext(t.ctx, t.s.bind(query), args...)
}

// write runs do inside a transaction and returns after it is safely stored. If do fails, only its
// own changes are undone. An error can also mean "stored, but we could not tell", so whatever a
// caller retries must be safe to do twice.
func (s *Store) write(ctx context.Context, do func(tx) error) error {
	j := job{ctx, do, make(chan error, 1)}
	select {
	case s.jobs <- j: // the writer has it and will answer
	case <-ctx.Done():
		return ctx.Err()
	case <-s.done:
		return ErrClosed
	}
	select {
	case err := <-j.result:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Store) writer() {
	defer close(s.done)
	for {
		select {
		case <-s.quit:
			return
		case first := <-s.jobs:
			s.commit(s.waiting(first))
		}
	}
}

func (s *Store) stopWriter() {
	select {
	case <-s.quit:
	default:
		close(s.quit)
	}
	<-s.done
}

func (s *Store) waiting(first job) []job {
	group := []job{first}
	for len(group) < maxGroup {
		select {
		case j := <-s.jobs:
			group = append(group, j)
		default:
			return group
		}
	}
	return group
}

func (s *Store) commit(group []job) {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	results := make([]error, len(group))
	err := s.run(ctx, group, results)
	if err != nil {
		// The connection may be broken, or halfway through something. Start afresh next time.
		s.disconnect()
	}
	for i, j := range group {
		if err != nil {
			results[i] = err
		}
		j.result <- results[i]
	}
}

// run fills in each job's own error. The error it returns means that nothing was stored for anyone,
// as far as we know.
func (s *Store) run(ctx context.Context, group []job, results []error) error {
	t, err := s.begin(ctx)
	if err != nil {
		return err
	}
	defer t.Rollback()
	for i, j := range group {
		if results[i] = j.ctx.Err(); results[i] != nil {
			continue // its caller has left
		}
		if _, err := t.ExecContext(ctx, `SAVEPOINT job`); err != nil {
			return err
		}
		if results[i] = attempt(j.do, tx{ctx, s, t, by(j.ctx)}); results[i] != nil {
			if _, err := t.ExecContext(ctx, `ROLLBACK TO SAVEPOINT job`); err != nil {
				return errors.Join(results[i], err)
			}
		}
		if _, err := t.ExecContext(ctx, `RELEASE SAVEPOINT job`); err != nil {
			return err
		}
	}
	return t.Commit()
}

// begin tries a second time on a new connection, since nothing has been written yet.
func (s *Store) begin(ctx context.Context) (*sql.Tx, error) {
	if s.conn != nil {
		if t, err := s.conn.BeginTx(ctx, nil); err == nil {
			return t, nil
		}
		s.disconnect()
	}
	if err := s.connect(ctx); err != nil {
		return nil, err
	}
	return s.conn.BeginTx(ctx, nil)
}

// attempt keeps one bad request from stopping the writer, and with it the whole server.
func attempt(do func(tx) error, t tx) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("a database change crashed")
		}
	}()
	return do(t)
}
