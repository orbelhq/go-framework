package database_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/database"
)

func TestOnPostgreSQLTheMigrationIsRecordedWithNumberedPlaceholders(t *testing.T) {
	// SQLite reads $1 and $2 too: it stands in for PostgreSQL.
	db, dir := open(t), t.TempDir()
	write(t, dir, "0001_create_users.sql", "CREATE TABLE users (id INTEGER PRIMARY KEY);")

	if applied, err := database.Migrate(t.Context(), db, database.Postgres, dir); err != nil || len(applied) != 1 {
		t.Errorf("Migrate = %v, %v, want 0001_create_users.sql", applied, err)
	}
}

func TestOnMySQLAFailingMigrationTellsWhatIsAlreadyCommitted(t *testing.T) {
	// SQLite reads the placeholders of MySQL: it stands in for MySQL.
	db, dir := open(t), t.TempDir()
	write(t, dir, "0001_broken.sql", "CREATE TABLE half_done (id INTEGER);\nINSERT INTO nowhere VALUES (1);\n")

	_, err := database.Migrate(t.Context(), db, database.MySQL, dir)
	if message := fmt.Sprint(err); !strings.HasPrefix(message, "0001_broken.sql: ") ||
		!strings.Contains(message, "MySQL committed") {
		t.Errorf("Migrate = %v, want the file and what MySQL committed", err)
	}

	_, err = database.Migrate(t.Context(), db, database.SQLite, dir)
	if err == nil || strings.Contains(err.Error(), "MySQL") {
		t.Errorf("Migrate on SQLite = %v, want the error alone", err)
	}
}

func TestMigrateRefusesAFileOutsideItsFolder(t *testing.T) {
	db, dir, outside := open(t), t.TempDir(), t.TempDir()
	write(t, outside, "0001_create_users.sql", "CREATE TABLE users (id INTEGER PRIMARY KEY);")

	if err := os.Symlink(filepath.Join(outside, "0001_create_users.sql"), filepath.Join(dir, "0001.sql")); err != nil {
		t.Fatal(err)
	}

	if applied, err := database.Migrate(t.Context(), db, database.SQLite, dir); err == nil || len(applied) != 0 {
		t.Errorf("Migrate = %v, %v, want the link refused", applied, err)
	}
}

func TestStatusReportsAFolderItCannotOpen(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "migrations")
	write(t, filepath.Dir(folder), "migrations", "")

	if _, err := database.Status(t.Context(), open(t), folder); err == nil {
		t.Error("Status listed a file as a folder")
	}

	if _, err := database.NewMigration(folder, "create_users"); err == nil {
		t.Error("NewMigration wrote in a file")
	}
}

func TestStatusReportsADatabaseThatFails(t *testing.T) {
	db := open(t)
	_ = db.Close()

	if _, err := database.Status(t.Context(), db, t.TempDir()); err == nil {
		t.Error("Status read a closed database")
	}
}

func TestStatusOfAMissingFolderIsEmpty(t *testing.T) {
	if status, err := database.Status(t.Context(), open(t), filepath.Join(t.TempDir(), "none")); err != nil ||
		len(status) != 0 {
		t.Errorf("Status = %v, %v, want nothing", status, err)
	}
}

func TestStatusReportsAMigrationsTableItCannotRead(t *testing.T) {
	for name, table := range map[string]string{
		"without applied_at": "CREATE TABLE migrations (name TEXT)",
		"with a null date": "CREATE TABLE migrations (name TEXT, applied_at TEXT); " +
			"INSERT INTO migrations VALUES ('a', NULL)",
	} {
		t.Run(name, func(t *testing.T) {
			db := open(t)

			if _, err := db.ExecContext(t.Context(), table); err != nil {
				t.Fatal(err)
			}

			if _, err := database.Status(t.Context(), db, t.TempDir()); err == nil {
				t.Error("Status read the migrations table")
			}
		})
	}
}

func TestCreateReportsAFolderItCannotMake(t *testing.T) {
	file := filepath.Join(t.TempDir(), "migrations")
	write(t, filepath.Dir(file), "migrations", "")

	if _, err := database.NewMigration(file, "create_users"); err == nil {
		t.Error("Create made a folder over a file")
	}
}

func TestMigrateReportsATransactionItCannotBegin(t *testing.T) {
	db := sql.OpenDB(noTransactions{base: open(t).Driver(), name: filepath.Join(t.TempDir(), "app.sqlite")})
	defer func() { _ = db.Close() }()

	dir := t.TempDir()
	write(t, dir, "0001_create_users.sql", "CREATE TABLE users (id INTEGER PRIMARY KEY);")

	if _, err := database.Migrate(t.Context(), db, database.SQLite, dir); !errors.Is(err, errNoTransactions) {
		t.Errorf("Migrate = %v, want %v", err, errNoTransactions)
	}
}

var errNoTransactions = errors.New("no transactions")

// noTransactions is a SQLite database whose connections refuse to begin a transaction.
type noTransactions struct {
	base driver.Driver
	name string
}

func (d noTransactions) Connect(context.Context) (driver.Conn, error) {
	conn, err := d.base.Open(d.name)

	return noBegin{Conn: conn}, err
}

func (d noTransactions) Driver() driver.Driver { return d.base }

type noBegin struct{ driver.Conn }

func (noBegin) Begin() (driver.Tx, error) { return nil, errNoTransactions }

func TestAMigrationThatDropsTheMigrationsTableIsRolledBack(t *testing.T) {
	db, dir := open(t), t.TempDir()
	write(t, dir, "0001_drop_migrations.sql", "CREATE TABLE users (id INTEGER); DROP TABLE migrations;")

	if _, err := database.Migrate(t.Context(), db, database.SQLite, dir); err == nil {
		t.Fatal("Migrate recorded a migration without its table")
	}

	if _, err := db.ExecContext(t.Context(), "SELECT id FROM users"); err == nil {
		t.Error("the migration was kept")
	}
}

func TestNewMigrationReportsAFolderItCannotList(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root lists any folder")
	}

	dir := t.TempDir()

	// Once write-only, the folder cannot be listed.
	if err := os.Chmod(dir, 0o200); err != nil {
		t.Fatal(err)
	}

	if _, err := database.NewMigration(dir, "create_users"); err == nil {
		t.Error("NewMigration numbered a migration in a folder it cannot list")
	}
}
