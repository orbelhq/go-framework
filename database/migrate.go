package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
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
	db, dialect, err := OpenForMigrations(databaseURL)
	if err != nil {
		return nil, err
	}

	applied, err := Migrate(ctx, db, dialect, dir)

	return applied, errors.Join(err, db.Close())
}

// Migrate applies, in name order, each file of dir not applied yet, every one in a transaction, and returns the
// names of the files it applied. On MySQL, a CREATE, ALTER or DROP commits at once, inside a transaction too: a file
// that fails halfway keeps the statements before the one that failed and is not recorded. Its error says so; undo
// those statements before migrating again, or keep one such statement per file.
func Migrate(ctx context.Context, db *sql.DB, dialect, dir string) ([]string, error) {
	status, err := Status(ctx, db, dir)
	if err != nil {
		return nil, err
	}

	applied := []string{}

	for _, migration := range status {
		if migration.AppliedAt != "" {
			continue
		}

		if err := apply(ctx, db, dialect, dir, migration.Name); err != nil {
			return applied, err
		}

		applied = append(applied, migration.Name)
	}

	return applied, nil
}

// Status lists the files of dir in name order, with when each was applied.
func Status(ctx context.Context, db *sql.DB, dir string) ([]Migration, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		return nil, err
	}

	done, err := appliedAt(ctx, db)
	migrations := make([]Migration, len(files))

	for i, file := range files {
		migrations[i] = Migration{Name: filepath.Base(file), AppliedAt: done[filepath.Base(file)]}
	}

	return migrations, err
}

// NewMigration writes the next migration of dir, 0002_create_posts.sql for "create_posts", and returns its path.
func NewMigration(dir, name string) (string, error) {
	if !noun.IsSnake(name) {
		return "", fmt.Errorf("orbel: name the migration in snake_case, such as create_posts, not %q", name)
	}

	files, _ := filepath.Glob(filepath.Join(dir, "*.sql"))
	next := 1

	for _, file := range files {
		number, _ := strconv.Atoi(strings.SplitN(filepath.Base(file), "_", 2)[0])
		next = max(next, number+1)
	}

	file := filepath.Join(dir, fmt.Sprintf("%04d_%s.sql", next, name))
	content := "-- " + name + ": applied once by orbel migrate, in a transaction.\n" +
		"-- On MySQL, each CREATE, ALTER or DROP commits at once: keep one of them per file.\n"

	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}

	return file, os.WriteFile(file, []byte(content), 0o600)
}

func apply(ctx context.Context, db *sql.DB, dialect, dir, name string) error {
	content, err := read(dir, name)
	if err != nil {
		return err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	// Once committed, the rollback does nothing.
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, string(content)); err != nil {
		return failed(dialect, name, err)
	}

	if _, err := tx.ExecContext(ctx, insertMigration(dialect), name, time.Now().UTC().Format(time.DateTime)); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	return tx.Commit()
}

func appliedAt(ctx context.Context, db *sql.DB) (map[string]string, error) {
	if _, err := db.ExecContext(ctx, createMigrations); err != nil {
		return nil, err
	}

	rows, err := db.QueryContext(ctx, "SELECT name, applied_at FROM migrations")
	if err != nil {
		return nil, err
	}

	defer func() { _ = rows.Close() }()

	done := map[string]string{}

	for rows.Next() {
		var name, at string

		if err := rows.Scan(&name, &at); err != nil {
			return nil, err
		}

		done[name] = at
	}

	return done, rows.Err()
}

// failed is the error of a migration file that fails. On MySQL, it tells that the CREATE, ALTER or DROP before the
// failing statement are already committed.
func failed(dialect, name string, err error) error {
	if dialect == "mysql" {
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
func insertMigration(dialect string) string {
	if dialect == "postgres" {
		return "INSERT INTO migrations (name, applied_at) VALUES ($1, $2)"
	}

	return "INSERT INTO migrations (name, applied_at) VALUES (?, ?)"
}
