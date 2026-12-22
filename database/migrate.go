package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"time"
)

const createMigrations = "CREATE TABLE IF NOT EXISTS migrations " +
	"(name VARCHAR(255) PRIMARY KEY, applied_at VARCHAR(32) NOT NULL)"

// Migration is a file of dir, and when it was applied (UTC, "" while pending).
type Migration struct {
	Name      string `json:"name"`
	AppliedAt string `json:"applied_at"`
}

// MigrateURL opens the database of the URL as OpenForMigrations does, applies the migrations of dir with Migrate
// and closes it: orbel migrate, or a program that migrates its database as it starts.
func MigrateURL(ctx context.Context, databaseURL, dir string) ([]string, error) {
	db, dialect, err := OpenForMigrations(ctx, databaseURL)
	if err != nil {
		return nil, err
	}

	applied, err := Migrate(ctx, db, dialect, dir)

	return applied, errors.Join(err, db.Close())
}

// migrator applies the migration files of dir to the database, on one connection, and checks each file before
// its commit.
type migrator struct {
	conn    *sql.Conn
	dialect Dialect
	dir     string
	keys    foreignKeys
}

// session runs statements: the *sql.DB of Status, or the *sql.Conn of a run.
type session interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Migrate applies, in name order, each file of dir not applied yet, every one in a transaction, and returns the names
// of the files it applied. It takes one connection of db for the whole run. Two runs at once, such as two instances
// that migrate as they start, apply each file once: on MySQL, a run holds a lock of the database while it reads which
// files are pending and applies them, and the other waits for it; on PostgreSQL and SQLite, a run records a file before
// it runs it, and the other waits on that row, then skips the file, which it does not return. SQLite waits for its busy
// timeout, 5 seconds with the defaults of Open: a file that runs longer makes the other run fail, which, run again,
// finds it applied. A file that drops the migrations table, or deletes its own row there, fails on PostgreSQL and
// SQLite.
//
// On SQLite with the foreign keys on, they are off while the files run, so that a file can rebuild a table as SQLite
// documents it; ON DELETE and ON UPDATE actions do not run either, so a file deletes or changes the child rows
// itself. A file after which more rows have no parent row than before it fails; finding them scans the database
// before and after each file. The check counts those rows: it misses a file that repairs one and breaks another, and
// one that leaves a REFERENCES to a table it dropped while that table has no child row; another connection that
// deletes such a row between the count and the transaction of a file hides one that the file leaves.
//
// On MySQL, a CREATE, ALTER or DROP commits at once, inside a transaction too: a file that fails halfway keeps the
// statements before the one that failed and is not recorded. Its error says so; undo those statements before
// migrating again, or keep one such statement per file.
func Migrate(ctx context.Context, db *sql.DB, dialect Dialect, dir string) ([]string, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}

	applied, err := migrateLocked(ctx, conn, dialect, dir)

	return applied, errors.Join(err, closeConn(conn))
}

// closeConn gives the connection of a run back to the pool; one that the run closed already is no error.
func closeConn(conn *sql.Conn) error {
	if err := conn.Close(); !errors.Is(err, sql.ErrConnDone) {
		return err
	}

	return nil
}

// migrateOn applies the pending files of dir on the connection, the foreign keys of SQLite off. They are turned back
// on even when the context of the run ends, since the connection goes back to the pool of the API.
func migrateOn(ctx context.Context, conn *sql.Conn, dialect Dialect, dir string) ([]string, error) {
	pending, err := pendingFiles(ctx, conn, dir)
	if err != nil {
		return nil, err
	}

	keys, err := keysOff(ctx, conn, dialect, pending)

	var applied []string
	if err == nil {
		applied, err = migrator{conn: conn, dialect: dialect, dir: dir, keys: keys}.applyAll(ctx, pending)
	}

	return applied, errors.Join(err, keys.restore(context.WithoutCancel(ctx), conn))
}

// applyAll applies the files in order, stops at the first that fails, and returns the names of those it applied.
func (m migrator) applyAll(ctx context.Context, names []string) ([]string, error) {
	var err error

	applied := []string{}

	for i := 0; i < len(names) && err == nil; i++ {
		applied, err = m.applyTo(ctx, applied, names[i])
	}

	return applied, err
}

// applyTo applies the file and adds its name to those applied. A file that another run applied meanwhile is left
// out, and is no error.
func (m migrator) applyTo(ctx context.Context, applied []string, name string) ([]string, error) {
	err := m.apply(ctx, name)
	if errors.Is(err, errAppliedByAnotherRun) {
		return applied, nil
	}

	if err != nil {
		return applied, err
	}

	return append(applied, name), nil
}

// migrationFiles are the names of the .sql files of dir, in name order; none when dir does not exist.
func migrationFiles(dir string) ([]string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, ignoreMissing(err)
	}

	return sqlFiles(root), root.Close()
}

// sqlFiles are the names of the .sql files of the folder, in name order. fs.Glob fails only on a malformed
// pattern, and this one is a constant.
func sqlFiles(folder *os.Root) []string {
	names, _ := fs.Glob(folder.FS(), "*.sql")

	return names
}

// ignoreMissing is the error, nil for a folder that does not exist.
func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}

// apply runs a migration file and records it, in one transaction. The rows without their parent row are counted
// before it begins, afresh for each file, since another connection may change them between two files: a transaction
// that starts with a read fails at once on the lock of another writer, its busy timeout aside, unless it begins with
// the write lock (_txlock=immediate, the default of Open).
func (m migrator) apply(ctx context.Context, name string) error {
	before, err := m.keys.count(ctx, m.conn)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	return m.applyFrom(ctx, name, before)
}

// applyFrom runs a migration file and records it, in one transaction, given the rows without their parent row
// before it.
func (m migrator) applyFrom(ctx context.Context, name string, before int) error {
	tx, content, err := m.begin(ctx, name)
	if err != nil {
		return err
	}

	// Once committed, the rollback does nothing.
	defer func() { _ = tx.Rollback() }()

	if err := m.run(ctx, tx, name, content, before); err != nil {
		return err
	}

	return tx.Commit()
}

// begin reads a migration file and starts its transaction.
func (m migrator) begin(ctx context.Context, name string) (*sql.Tx, []byte, error) {
	content, err := read(m.dir, name)
	if err != nil {
		return nil, nil, err
	}

	tx, err := m.conn.BeginTx(ctx, nil)

	return tx, content, err
}

// run runs the file and records it in the migrations table. Where the CREATE, ALTER and DROP are transactional, it
// records the file first: a second run of the file at once waits on the row until the first commits, then finds it
// taken. MySQL commits at each of them, so it records the file last, once it ran, and its lock keeps a second run out.
func (m migrator) run(ctx context.Context, tx *sql.Tx, name string, content []byte, before int) error {
	if m.dialect.CommitsDDL() {
		return m.runThenRecord(ctx, tx, name, content, before)
	}

	return m.claimThenRun(ctx, tx, name, content, before)
}

// runThenRecord runs the file, then records it.
func (m migrator) runThenRecord(ctx context.Context, tx *sql.Tx, name string, content []byte, before int) error {
	if err := m.runFile(ctx, tx, name, content, before); err != nil {
		return err
	}

	return m.record(ctx, tx, name)
}

// runFile runs the statements of the file, and refuses it when it leaves more rows without their parent row than
// before it.
func (m migrator) runFile(ctx context.Context, tx *sql.Tx, name string, content []byte, before int) error {
	if _, err := tx.ExecContext(ctx, string(content)); err != nil {
		return failed(m.dialect, name, err)
	}

	if err := m.keys.check(ctx, tx, before); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	return nil
}

// record writes the file in the migrations table, in the transaction of the file.
func (m migrator) record(ctx context.Context, tx *sql.Tx, name string) error {
	appliedAt := time.Now().UTC().Format(time.DateTime)
	if _, err := tx.ExecContext(ctx, insertMigration(m.dialect), name, appliedAt); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	return nil
}

// failed is the error of a migration file that fails. On MySQL, it tells that the CREATE, ALTER or DROP before the
// failing statement are already committed.
func failed(dialect Dialect, name string, err error) error {
	if dialect.CommitsDDL() {
		return fmt.Errorf("%s: %w (MySQL committed each CREATE, ALTER or DROP before the failing statement: "+
			"undo them before migrating again)", name, err)
	}

	return fmt.Errorf("%s: %w", name, err)
}

// read reads a migration file without leaving dir.
func read(dir, name string) ([]byte, error) {
	file, err := os.OpenInRoot(dir, name)
	if err != nil {
		return nil, err
	}

	content, err := io.ReadAll(file)

	return content, errors.Join(err, file.Close())
}

// insertMigration records a migration, with the placeholders of the dialect.
func insertMigration(dialect Dialect) string {
	return "INSERT INTO migrations (name, applied_at) VALUES (" + dialect.Placeholder(1) + ", " +
		dialect.Placeholder(2) + ")"
}
