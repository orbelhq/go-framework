package database_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/v2/database"
)

func TestOnPostgreSQLTheMigrationIsRecordedWithNumberedPlaceholders(t *testing.T) {
	// SQLite reads $1 and $2 too: it stands in for PostgreSQL.
	db, dir := hooked(t, refusingNothing), t.TempDir()
	write(t, filepath.Join(dir, "0001_create_users.sql"), "CREATE TABLE users (id INTEGER PRIMARY KEY);")

	if applied, err := database.Migrate(t.Context(), as(db, database.Postgres), dir); err != nil || len(applied) != 1 {
		t.Errorf("Migrate = %v, %v, want 0001_create_users.sql", applied, err)
	}
}

func TestOnMySQLAFailingMigrationTellsWhatIsAlreadyCommitted(t *testing.T) {
	// SQLite reads the placeholders of MySQL: it stands in for MySQL.
	db, dir := hooked(t, onMySQL(func(string) {})), t.TempDir()
	write(t, filepath.Join(dir, "0001_broken.sql"),
		"CREATE TABLE half_done (id INTEGER);\nINSERT INTO nowhere VALUES (1);\n")

	_, mysqlErr := database.Migrate(t.Context(), as(db, database.MySQL), dir)
	onSQLite := migrate(t, db, dir)
	mysql := fmt.Sprint(mysqlErr)

	if got := []bool{
		strings.HasPrefix(mysql, "0001_broken.sql: "), strings.Contains(mysql, "MySQL committed"),
		strings.HasPrefix(onSQLite, "[] 0001_broken.sql: "), strings.Contains(onSQLite, "MySQL"),
	}; !slices.Equal(got, []bool{true, true, true, false}) {
		t.Errorf("Migrate on MySQL = %s, on SQLite = %s, want what MySQL committed on MySQL only", mysql, onSQLite)
	}
}

func TestMigrateRefusesAFileOutsideItsFolder(t *testing.T) {
	db, dir, outside := open(t), t.TempDir(), t.TempDir()
	write(t, filepath.Join(outside, "0001_create_users.sql"), "CREATE TABLE users (id INTEGER PRIMARY KEY);")

	if err := os.Symlink(filepath.Join(outside, "0001_create_users.sql"), filepath.Join(dir, "0001.sql")); err != nil {
		t.Fatal(err)
	}

	if got := migrate(t, db, dir); !strings.Contains(got, "0001.sql: path escapes") {
		t.Errorf("Migrate = %s, want the link refused", got)
	}
}

func TestStatusReportsAFolderItCannotOpen(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "migrations")
	write(t, folder, "")

	if _, err := database.Status(t.Context(), open(t), folder); err == nil {
		t.Error("Status listed a file as a folder")
	}

	if got := migrate(t, open(t), folder); !strings.Contains(got, "not a directory") {
		t.Errorf("Migrate of a file = %s, want its error", got)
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
	tables := map[string]string{
		"without applied_at": "CREATE TABLE migrations (name TEXT)",
		"with a null date": "CREATE TABLE migrations (name TEXT, applied_at TEXT); " +
			"INSERT INTO migrations VALUES ('a', NULL)",
	}

	read := slices.DeleteFunc(slices.Sorted(maps.Keys(tables)), func(name string) bool {
		return statusFails(t, tables[name])
	})

	if len(read) > 0 {
		t.Errorf("Status read the migrations table %v", read)
	}
}

// statusFails tells whether Status fails on a database whose migrations table is created by the statement.
func statusFails(t *testing.T, table string) bool {
	t.Helper()

	db := open(t)

	if _, err := db.ExecContext(t.Context(), table); err != nil {
		t.Fatal(err)
	}

	_, err := database.Status(t.Context(), db, t.TempDir())

	return err != nil
}

func TestCreateReportsAFolderItCannotMake(t *testing.T) {
	file := filepath.Join(t.TempDir(), "migrations")
	write(t, filepath.Join(filepath.Dir(file), "migrations"), "")

	if _, err := database.NewMigration(file, "create_users"); err == nil {
		t.Error("Create made a folder over a file")
	}
}

func TestMigrateReportsATransactionItCannotBegin(t *testing.T) {
	pool := sql.OpenDB(noTransactions{base: open(t).Driver(), name: filepath.Join(t.TempDir(), "app.sqlite")})
	defer func() { _ = pool.Close() }()

	db, dir := &database.DB{DB: pool, Dialect: database.SQLite}, t.TempDir()
	write(t, filepath.Join(dir, "0001_create_users.sql"), "CREATE TABLE users (id INTEGER PRIMARY KEY);")

	if _, err := database.Migrate(t.Context(), db, dir); !errors.Is(err, errNoTransactions) {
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
	write(t, filepath.Join(dir, "0001_drop_migrations.sql"), "CREATE TABLE users (id INTEGER); DROP TABLE migrations;")

	if _, err := database.Migrate(t.Context(), db, dir); err == nil {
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

	if _, err := database.NewMigration(writeOnlyDir(t), "create_users"); err == nil {
		t.Error("NewMigration numbered a migration in a folder it cannot list")
	}
}

// writeOnlyDir is a folder that cannot be listed.
func writeOnlyDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	if err := os.Chmod(dir, 0o200); err != nil {
		t.Fatal(err)
	}

	return dir
}

func TestNewMigrationReportsAFileItCannotWrite(t *testing.T) {
	if _, err := database.NewMigration(t.TempDir(), strings.Repeat("a", 300)); err == nil {
		t.Error("NewMigration wrote a file whose name is too long for the disk")
	}
}

func TestNewMigrationReportsAParentItCannotMake(t *testing.T) {
	dangling := filepath.Join(t.TempDir(), "database")

	if err := os.Symlink("missing", dangling); err != nil {
		t.Fatal(err)
	}

	if _, err := database.NewMigration(filepath.Join(dangling, "migrations"), "create_users"); err == nil {
		t.Error("NewMigration made a folder over a link to nothing")
	}
}

func TestANewMigrationNamesTheIDColumnOfEachDatabaseAndApplies(t *testing.T) {
	dir := t.TempDir()
	if _, err := database.NewMigration(dir, "create_posts"); err != nil {
		t.Fatal(err)
	}

	content, err := fs.ReadFile(os.DirFS(dir), "0001_create_posts.sql")
	got := []bool{err == nil, migrate(t, open(t), dir) == "[0001_create_posts.sql] <nil>"}
	got = append(got, hasAll(string(content), "INTEGER PRIMARY KEY AUTOINCREMENT",
		"BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY", "BIGINT AUTO_INCREMENT PRIMARY KEY"))

	if !slices.Equal(got, []bool{true, true, true}) {
		t.Errorf("NewMigration wrote %q, read, applied and with each id column: %v, want all", content, got)
	}
}

// hasAll tells whether the text holds each of the parts.
func hasAll(text string, parts ...string) bool {
	return !slices.ContainsFunc(parts, func(part string) bool { return !strings.Contains(text, part) })
}
