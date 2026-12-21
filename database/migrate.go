package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/orbelhq/go-framework/internal/noun"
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

// migrator applies the migration files of dir to the database.
type migrator struct {
	db      *sql.DB
	dialect Dialect
	dir     string
}

// Migrate applies, in name order, each file of dir not applied yet, every one in a transaction, and returns the
// names of the files it applied. On MySQL, a CREATE, ALTER or DROP commits at once, inside a transaction too: a file
// that fails halfway keeps the statements before the one that failed and is not recorded. Its error says so; undo
// those statements before migrating again, or keep one such statement per file.
func Migrate(ctx context.Context, db *sql.DB, dialect Dialect, dir string) ([]string, error) {
	status, err := Status(ctx, db, dir)
	if err != nil {
		return nil, err
	}

	return migrator{db: db, dialect: dialect, dir: dir}.applyAll(ctx, pendingNames(status))
}

// pendingNames are the names of the migrations not applied yet, in name order.
func pendingNames(status []Migration) []string {
	pending := slices.DeleteFunc(slices.Clone(status), func(migration Migration) bool {
		return migration.AppliedAt != ""
	})
	names := make([]string, len(pending))

	for i, migration := range pending {
		names[i] = migration.Name
	}

	return names
}

// applyAll applies the files in order, stops at the first that fails, and returns the names of those it applied.
func (m migrator) applyAll(ctx context.Context, names []string) ([]string, error) {
	var err error

	count := 0

	for ; count < len(names) && err == nil; count++ {
		err = m.apply(ctx, names[count])
	}

	return appliedOf(names, count, err), err
}

// appliedOf are the names of the files applied, the count tried less the one that failed.
func appliedOf(names []string, count int, err error) []string {
	if err != nil {
		count--
	}

	return append([]string{}, names[:count]...)
}

// Status lists the files of dir in name order, with when each was applied.
func Status(ctx context.Context, db *sql.DB, dir string) ([]Migration, error) {
	names, err := migrationFiles(dir)
	if err != nil {
		return nil, err
	}

	done, err := appliedAt(ctx, db)
	if err != nil {
		return nil, err
	}

	return withDates(names, done), nil
}

// withDates are the migrations of the names, with when each was applied.
func withDates(names []string, done map[string]string) []Migration {
	migrations := make([]Migration, len(names))

	for i, name := range names {
		migrations[i] = Migration{Name: name, AppliedAt: done[name]}
	}

	return migrations
}

// migrationFiles are the names of the .sql files of dir, in name order; none when dir does not exist.
func migrationFiles(dir string) ([]string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, ignoreMissing(err)
	}

	names, err := fs.Glob(root.FS(), "*.sql")

	return names, errors.Join(err, root.Close())
}

// ignoreMissing is the error, nil for a folder that does not exist.
func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}

// NewMigration writes the next migration of dir, 0002_create_posts.sql for "create_posts", and returns its path.
func NewMigration(dir, name string) (string, error) {
	if !noun.IsSnake(name) {
		return "", fmt.Errorf("orbel: name the migration in snake_case, such as create_posts, not %q", name)
	}

	next, err := nextNumber(dir)
	if err != nil {
		return "", err
	}

	file := filepath.Join(dir, fmt.Sprintf("%04d_%s.sql", next, name))
	content := "-- " + name + ": applied once by orbel migrate, in a transaction.\n" +
		"-- On MySQL, each CREATE, ALTER or DROP commits at once: keep one of them per file.\n"

	return file, os.WriteFile(file, []byte(content), 0o600)
}

// nextNumber is the number of the next migration of dir, which it creates if needed.
func nextNumber(dir string) (int, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return 0, err
	}

	names, err := migrationFiles(dir)

	return nextAfter(names), err
}

// nextAfter is the number after the largest prefix of the names, 1 for none.
func nextAfter(names []string) int {
	next := 1

	for _, existing := range names {
		prefix, _, _ := strings.Cut(existing, "_")
		number, _ := strconv.Atoi(prefix)
		next = max(next, number+1)
	}

	return next
}

// apply runs a migration file and records it, in one transaction.
func (m migrator) apply(ctx context.Context, name string) error {
	tx, content, err := m.begin(ctx, name)
	if err != nil {
		return err
	}

	// Once committed, the rollback does nothing.
	defer func() { _ = tx.Rollback() }()

	if err := m.run(ctx, tx, name, content); err != nil {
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

	tx, err := m.db.BeginTx(ctx, nil)

	return tx, content, err
}

// run runs the statements of the file, then records it in the migrations table.
func (m migrator) run(ctx context.Context, tx *sql.Tx, name string, content []byte) error {
	if _, err := tx.ExecContext(ctx, string(content)); err != nil {
		return failed(m.dialect, name, err)
	}

	appliedAt := time.Now().UTC().Format(time.DateTime)
	if _, err := tx.ExecContext(ctx, insertMigration(m.dialect), name, appliedAt); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	return nil
}

// appliedAt reads when each migration was applied, from the migrations table, which it creates if needed.
func appliedAt(ctx context.Context, db *sql.DB) (map[string]string, error) {
	if _, err := db.ExecContext(ctx, createMigrations); err != nil {
		return nil, err
	}

	rows, err := db.QueryContext(ctx, "SELECT name, applied_at FROM migrations")
	if err != nil {
		return nil, err
	}

	defer func() { _ = rows.Close() }()

	return scanApplied(rows)
}

// scanApplied reads the rows of the migrations table, until one fails.
func scanApplied(rows *sql.Rows) (map[string]string, error) {
	done := map[string]string{}

	var err error

	for err == nil && rows.Next() {
		err = scanMigration(rows, done)
	}

	return done, errors.Join(err, rows.Err())
}

// scanMigration reads one row of the migrations table into done.
func scanMigration(rows *sql.Rows, done map[string]string) error {
	var name, at string

	err := rows.Scan(&name, &at)
	done[name] = at

	return err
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
