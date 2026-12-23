package database

import (
	"context"
	"database/sql"
	"errors"
)

// The statements of the lock that a run holds on MySQL. A MySQL lock is for the whole server: its name holds the
// database, in 57 characters, under the 64 that MySQL allows. The wait of -1 has no end but that of the context.
const (
	takeLock    = "SELECT GET_LOCK(CONCAT('orbel.migrations.', SHA1(DATABASE())), -1)"
	releaseLock = "DO RELEASE_LOCK(CONCAT('orbel.migrations.', SHA1(DATABASE())))"
)

// errNotLocked tells that MySQL did not give the lock of the migrations.
var errNotLocked = errors.New("cannot take the lock of the migrations of the database")

// runLocked applies the pending files while the connection holds the lock of the migrations, from the read of which are
// pending on, so that a second run waits for it, then finds them applied.
func (m migrator) runLocked(ctx context.Context) ([]string, error) {
	if err := lock(ctx, m.conn, m.dialect); err != nil {
		return nil, err
	}

	applied, err := m.runPending(ctx)

	return applied, errors.Join(err, unlock(context.WithoutCancel(ctx), m.conn, m.dialect))
}

// lock takes the lock of the migrations on MySQL, where each CREATE, ALTER or DROP commits at once: the row of a file
// cannot wait in its transaction for the run that applies it. The other databases need no lock: there, two runs of a
// file meet on the row of the file in the migrations table (migrate_claim.go).
func lock(ctx context.Context, conn *sql.Conn, dialect Dialect) error {
	if !dialect.CommitsDDL() {
		return nil
	}

	return take(ctx, conn)
}

// take waits for the lock of the migrations, which GET_LOCK gives with 1.
func take(ctx context.Context, conn *sql.Conn) error {
	var taken sql.NullInt64

	err := conn.QueryRowContext(ctx, takeLock).Scan(&taken)
	if err == nil && taken.Int64 != 1 {
		err = errNotLocked
	}

	return err
}

// unlock releases the lock of the migrations on MySQL. A lock is for the session of MySQL: a connection that cannot
// release it is closed rather than given back to the pool, which releases it.
func unlock(ctx context.Context, conn *sql.Conn, dialect Dialect) error {
	if !dialect.CommitsDDL() {
		return nil
	}

	_, err := conn.ExecContext(ctx, releaseLock)
	if err != nil {
		discard(conn)
	}

	return err
}
