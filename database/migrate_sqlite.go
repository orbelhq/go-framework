package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
)

// foreignKeys guards the foreign keys of SQLite while the files of a run are applied: they were on, the run turns
// them off and back on. The zero value guards nothing: another database, a run with nothing to apply, or keys that
// the project turned off.
type foreignKeys struct {
	guarded bool
}

// countViolations counts the rows whose parent row is missing. It scans the whole database, once before and once
// after each file.
const countViolations = "SELECT count(*) FROM pragma_foreign_key_check"

// shownOrphans is how many rows the error of a file names: a file can leave millions of them.
const shownOrphans = 10

// keysOff turns the foreign keys of the connection off for the run when it guards them. PRAGMA foreign_keys does
// nothing in a transaction, so it is set before the first file. When it fails, the keys are still restored.
func keysOff(ctx context.Context, conn *sql.Conn, dialect Dialect, pending []string) (foreignKeys, error) {
	guard, err := guardable(ctx, conn, dialect, pending)
	if err != nil || !guard {
		return foreignKeys{}, err
	}

	_, err = conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF")

	return foreignKeys{guarded: true}, err
}

// guardable tells whether the run guards the foreign keys: on SQLite, with files to apply, and the keys on. A run with
// nothing to apply does not scan the database.
func guardable(ctx context.Context, conn *sql.Conn, dialect Dialect, pending []string) (bool, error) {
	if dialect != SQLite || len(pending) == 0 {
		return false, nil
	}

	return keysEnabled(ctx, conn)
}

// keysEnabled tells whether the foreign keys of the connection are on.
func keysEnabled(ctx context.Context, conn *sql.Conn) (bool, error) {
	var on bool
	err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&on)

	return on, err
}

// reader reads one row: the *sql.Conn of a run, or the *sql.Tx of a file.
type reader interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// count is how many rows of the database have no parent row; 0 when nothing is guarded.
func (k foreignKeys) count(ctx context.Context, tx reader) (int, error) {
	if !k.guarded {
		return 0, nil
	}

	var rows int
	if err := tx.QueryRowContext(ctx, countViolations).Scan(&rows); err != nil {
		return 0, fmt.Errorf("cannot check the foreign keys: %w (a foreign key mismatch names the table whose "+
			"REFERENCES to repair, in a file applied with ?_pragma=foreign_keys(0) at the end of DATABASE_URL)", err)
	}

	return rows, nil
}

// check refuses a file after which more rows have no parent row than before it.
func (k foreignKeys) check(ctx context.Context, tx *sql.Tx, before int) error {
	after, err := k.count(ctx, tx)
	if err != nil || after <= before {
		return err
	}

	return orphans(ctx, tx, before, after)
}

// restore turns the foreign keys of the connection back on, when the run turned them off. When they are not on after,
// as when the transaction of a file whose context ended is still being rolled back, the connection is closed rather
// than given back to the pool with its keys off.
func (k foreignKeys) restore(ctx context.Context, conn *sql.Conn) error {
	if !k.guarded {
		return nil
	}

	err := keysOn(ctx, conn)
	if err != nil {
		discard(conn)
	}

	return err
}

// errKeysStillOff tells that the foreign keys of the connection stayed off after the run.
var errKeysStillOff = errors.New("the foreign keys stay off: the connection is closed rather than given back")

// keysOn turns the foreign keys of the connection on, and checks that they are.
func keysOn(ctx context.Context, conn *sql.Conn) error {
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		return err
	}

	return checkKeysOn(ctx, conn)
}

// checkKeysOn tells that the foreign keys of the connection stayed off, if they did.
func checkKeysOn(ctx context.Context, conn *sql.Conn) error {
	on, err := keysEnabled(ctx, conn)
	if err != nil {
		return err
	}

	if !on {
		return errKeysStillOff
	}

	return nil
}

// discard closes the connection instead of giving it back to the pool: Raw closes it when its function answers
// driver.ErrBadConn, the error that Raw then returns, whose value says nothing more.
func discard(conn *sql.Conn) {
	_ = conn.Raw(func(any) error { return driver.ErrBadConn })
}

// orphans is the error of a file that leaves more rows without their parent row, naming the first rows of the
// database that have none, which may be older than the file.
func orphans(ctx context.Context, tx *sql.Tx, before, after int) error {
	rows, err := tx.QueryContext(ctx, "SELECT \"table\", rowid, parent FROM pragma_foreign_key_check LIMIT ?",
		shownOrphans)
	if err != nil {
		return err
	}

	defer func() { _ = rows.Close() }()

	names, err := orphanNames(rows)

	return errors.Join(fmt.Errorf("the rows without their parent row go from %d to %d; the first of the database: %s",
		before, after, strings.Join(names, ", ")), err)
}

// orphanNames names the rows of pragma_foreign_key_check, until one fails.
func orphanNames(rows *sql.Rows) ([]string, error) {
	var (
		names []string
		err   error
	)

	for err == nil && rows.Next() {
		var (
			table, parent string
			row           sql.NullInt64
		)

		err = rows.Scan(&table, &row, &parent)
		names = append(names, orphanName(table, row, parent))
	}

	return names, errors.Join(err, rows.Err())
}

// orphanName names a row without its parent row; a table without rowid has no row id to give.
func orphanName(table string, row sql.NullInt64, parent string) string {
	if !row.Valid {
		return fmt.Sprintf("a row of %s with no row in %s", table, parent)
	}

	return fmt.Sprintf("%s row %d with no row in %s", table, row.Int64, parent)
}
