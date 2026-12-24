package database_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/orbelhq/go-framework/v2/database"
)

// filled holds what a file of SQLite can hold: foreign keys that make a cycle, a view, a virtual table with its own
// tables, and a name to quote.
const filled = `CREATE TABLE teams (id INTEGER PRIMARY KEY AUTOINCREMENT, lead_id INTEGER REFERENCES users (id));
CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, team_id INTEGER REFERENCES teams (id));
INSERT INTO teams (id) VALUES (1);
INSERT INTO users (id, team_id) VALUES (1, 1);
UPDATE teams SET lead_id = 1;
CREATE VIEW leads AS SELECT lead_id FROM teams;
CREATE VIRTUAL TABLE pages USING fts5(body);
CREATE TABLE "a ""b""" (id INTEGER);`

func TestEraseDropsEverythingFromSQLite(t *testing.T) {
	db := openFile(t)

	_, fillErr := db.ExecContext(t.Context(), filled)
	err := errors.Join(fillErr, database.Erase(t.Context(), db), database.Erase(t.Context(), db))

	var left int

	const count = "SELECT count(*) FROM sqlite_master WHERE name <> 'sqlite_sequence'"
	if err := errors.Join(err, db.QueryRowContext(t.Context(), count).Scan(&left)); err != nil || left != 0 {
		t.Errorf("left = %d, %v, want nothing", left, err)
	}
}

func TestEraseStopsWithItsContext(t *testing.T) {
	db := openFile(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := database.Erase(ctx, db); err == nil {
		t.Error("Erase = nil, want the end of the context")
	}
}

// openFile opens a new file of SQLite, until the end of the test.
func openFile(t *testing.T) *database.DB {
	t.Helper()

	db, err := database.OpenForMigrations(t.Context(), "sqlite:"+filepath.Join(t.TempDir(), "shop.sqlite"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	return db
}
