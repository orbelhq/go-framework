package database

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// The statements of the lock of the migrations, which answer 1 once this session holds it and 0 while another one does.
// A MySQL lock is for the whole server: its name holds the database, in 57 characters, under the 64 that MySQL allows.
// A PostgreSQL one is for its database.
const (
	takeMySQL    = "SELECT GET_LOCK(CONCAT('orbel.migrations.', SHA1(DATABASE())), 0)"
	takePostgres = "SELECT CAST(pg_try_advisory_lock(4282021136) AS INTEGER)"
)

// lockPause is the time between two questions about the lock.
const lockPause = 100 * time.Millisecond

// The statements that bound how long a migration waits for a table, 5 seconds: a CREATE, ALTER or DROP that waits
// behind a long transaction makes every later query on the table wait behind it. A file that must wait longer starts
// with its own SET LOCAL lock_timeout on PostgreSQL, SET SESSION lock_wait_timeout on MySQL.
const (
	// waitForRun lets a run wait on PostgreSQL, whatever the limits of the connection, for the run that applies the same
	// file; a file runs as long as it needs.
	waitForRun    = "SET LOCAL lock_timeout = 0; SET LOCAL statement_timeout = 0"
	boundPostgres = "SET LOCAL lock_timeout = '5s'"
	boundMySQL    = "SET SESSION lock_wait_timeout = 5 /*M!100100 , SESSION max_statement_time = 0 */"
)

// errNotLocked tells that the server could not answer about the lock of the migrations.
var errNotLocked = errors.New("cannot take the lock of the migrations of the database")

// runLocked applies the pending files. On MySQL, where each CREATE, ALTER or DROP commits at once, the row of a file
// cannot wait in its transaction for the run that applies it: the connection holds the lock of the migrations, from the
// read of which are pending to the end of its session, so that a second run waits for it, then finds them applied. On
// the other databases, two runs of a file meet on the row of the file in the migrations table (migrate_claim.go).
func (m migrator) runLocked(ctx context.Context) ([]string, error) {
	if !m.dialect.CommitsDDL() {
		return m.runPending(ctx)
	}

	if err := take(ctx, m.conn, takeMySQL); err != nil {
		return nil, err
	}

	return m.runPending(ctx)
}

// take asks for the lock until it is free or the context ends. The wait is here, not in the server: PostgreSQL counts a
// statement that waits there as one that CREATE INDEX CONCURRENTLY, in the run that holds the lock, must wait for, and
// stops one of the two; and MariaDB takes no wait without an end.
func take(ctx context.Context, conn *sql.Conn, statement string) error {
	isTaken, err := tryLock(ctx, conn, statement)
	for err == nil && !isTaken {
		pause(ctx)

		isTaken, err = tryLock(ctx, conn, statement)
	}

	return err
}

// pause waits between two questions about the lock, or until the context ends, which fails the next one.
func pause(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-time.After(lockPause):
	}
}

// tryLock takes the lock if it is free. A server that cannot tell answers NULL.
func tryLock(ctx context.Context, conn *sql.Conn, statement string) (bool, error) {
	var taken sql.NullInt64

	err := conn.QueryRowContext(ctx, statement).Scan(&taken)
	if err == nil && !taken.Valid {
		err = errNotLocked
	}

	return taken.Int64 == 1, err
}
