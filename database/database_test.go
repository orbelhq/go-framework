package database_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/database"
	_ "modernc.org/sqlite"
)

func open(t *testing.T) *sql.DB {
	t.Helper()
	db, dialect, err := database.Open(t.Context(), "sqlite:"+filepath.Join(t.TempDir(), "database.sqlite"))
	if err != nil || dialect != database.SQLite {
		t.Fatalf("Open = %q, %v", dialect, err)
	}

	return db
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestMigrateAppliesEachFileOnce(t *testing.T) {
	db, dir := open(t), t.TempDir()
	write(t, dir, "0001_create_users.sql", "CREATE TABLE users (id INTEGER PRIMARY KEY);")
	write(t, dir, "0002_create_posts.sql", "CREATE TABLE posts (id INTEGER PRIMARY KEY);")

	if applied, err := database.Migrate(t.Context(), db, database.SQLite, dir); err != nil || len(applied) != 2 {
		t.Fatalf("Migrate = %v, %v", applied, err)
	}

	if applied, err := database.Migrate(t.Context(), db, database.SQLite, dir); err != nil || len(applied) != 0 {
		t.Errorf("second Migrate = %v, %v", applied, err)
	}

	write(t, dir, "0003_broken.sql", "CREATE TABLE tags (id INTEGER PRIMARY KEY); NOT SQL;")
	applied, err := database.Migrate(t.Context(), db, database.SQLite, dir)
	if err == nil || !strings.HasPrefix(err.Error(), "0003_broken.sql: ") || len(applied) != 0 {
		t.Errorf("broken Migrate = %v, %v", applied, err)
	}

	status, _ := database.Status(t.Context(), db, dir)

	if status[0].AppliedAt == "" || status[2] != (database.Migration{Name: "0003_broken.sql"}) {
		t.Errorf("status = %v", status)
	}
}

func TestCreateWritesTheNextMigration(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "migrations")

	file, err := database.NewMigration(dir, "create_users")
	if err != nil || file != filepath.Join(dir, "0001_create_users.sql") {
		t.Fatalf("Create = %q, %v", file, err)
	}

	if file, _ := database.NewMigration(dir, "create_posts"); file != filepath.Join(dir, "0002_create_posts.sql") {
		t.Errorf("second Create = %q", file)
	}

	if _, err := database.NewMigration(dir, "Create Posts"); err == nil {
		t.Error("a name that is not snake_case was accepted")
	}
}

func TestOpenNeedsTheDriver(t *testing.T) {
	for databaseURL, driver := range map[string]string{
		"postgres://ada:secret@localhost/shop": "pgx",
		"postgresql://localhost/shop":          "pgx",
		"mysql://localhost/shop":               "mysql",
	} {
		if _, _, err := database.Open(t.Context(), databaseURL); err == nil ||
			!strings.Contains(err.Error(), "import the "+driver+" driver") {
			t.Errorf("Open(%s) = %v", databaseURL, err)
		}
	}
}

func TestOpenNeedsAURLOfAKnownDatabase(t *testing.T) {
	for databaseURL, want := range map[string]string{
		"oracle://localhost/shop": `not "oracle:"`, "storage/database.sqlite": `not ":"`, "::": "is not a URL",
	} {
		if _, _, err := database.Open(t.Context(), databaseURL); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Open(%s) = %v, want %s", databaseURL, err, want)
		}
	}
}

func TestMigrateURLOpensAppliesAndCloses(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "0001_create_users.sql", "CREATE TABLE users (id INTEGER PRIMARY KEY);")
	databaseURL := "sqlite:" + filepath.Join(t.TempDir(), "database.sqlite")

	if applied, err := database.MigrateURL(t.Context(), databaseURL, dir); err != nil || len(applied) != 1 {
		t.Errorf("MigrateURL = %v, %v", applied, err)
	}

	if applied, err := database.MigrateURL(t.Context(), "oracle://localhost/shop", dir); err == nil {
		t.Errorf("MigrateURL(oracle) = %v, want the error of the URL", applied)
	}
}

func TestOpenChecksThatTheDatabaseAnswers(t *testing.T) {
	databaseURL := "sqlite:" + filepath.Join(t.TempDir(), "missing", "database.sqlite")

	if _, _, err := database.Open(t.Context(), databaseURL); err == nil ||
		!strings.Contains(err.Error(), "does not answer") {
		t.Errorf("Open(%s) = %v, want the error of the database", databaseURL, err)
	}
}
