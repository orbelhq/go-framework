package database_test

import (
	"database/sql"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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

// writeAll writes the files of dir.
func writeAll(t *testing.T, dir string, files map[string]string) {
	t.Helper()

	for name, content := range files {
		write(t, dir, name, content)
	}
}

// migrate applies the migrations of dir on SQLite and writes the names it applied and the error.
func migrate(t *testing.T, db *sql.DB, dir string) string {
	t.Helper()

	applied, err := database.Migrate(t.Context(), db, database.SQLite, dir)

	return fmt.Sprint(applied, " ", err)
}

// statusOf is the status of the migrations of dir; an error fails the test.
func statusOf(t *testing.T, db *sql.DB, dir string) []database.Migration {
	t.Helper()

	status, err := database.Status(t.Context(), db, dir)
	if err != nil {
		t.Error(err)
	}

	return status
}

// openError is the error of Open, as text.
func openError(t *testing.T, databaseURL string) string {
	t.Helper()

	_, _, err := database.Open(t.Context(), databaseURL)

	return fmt.Sprint(err)
}

const createUsers = "CREATE TABLE users (id INTEGER PRIMARY KEY);"

func TestMigrateAppliesEachFileOnce(t *testing.T) {
	db, dir := open(t), t.TempDir()
	writeAll(t, dir, map[string]string{
		"0001_create_users.sql": createUsers, "0002_create_posts.sql": "CREATE TABLE posts (id INTEGER PRIMARY KEY);",
	})
	first, second := migrate(t, db, dir), migrate(t, db, dir)
	write(t, dir, "0003_broken.sql", "CREATE TABLE tags (id INTEGER PRIMARY KEY); NOT SQL;")
	broken, status := migrate(t, db, dir), statusOf(t, db, dir)

	got := []any{first, second, strings.HasPrefix(broken, "[] 0003_broken.sql: "), status[0].AppliedAt != "", status[2]}
	if want := []any{
		"[0001_create_users.sql 0002_create_posts.sql] <nil>", "[] <nil>", true, true,
		database.Migration{Name: "0003_broken.sql"},
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("first, second, broken, applied, pending = %v, want %v; broken: %s", got, want, broken)
	}
}

func TestCreateWritesTheNextMigration(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "migrations")

	first, err := database.NewMigration(dir, "create_users")
	second, _ := database.NewMigration(dir, "create_posts")
	_, refused := database.NewMigration(dir, "Create Posts")

	got := []any{first, err, second, refused != nil}
	want := []any{filepath.Join(dir, "0001_create_users.sql"), nil, filepath.Join(dir, "0002_create_posts.sql"), true}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("first, error, second, snake_case refused = %v, want %v", got, want)
	}
}

func TestOpenNeedsTheDriver(t *testing.T) {
	drivers := map[string]string{
		"postgres://ada:secret@localhost/shop": "pgx",
		"postgresql://localhost/shop":          "pgx",
		"mysql://localhost/shop":               "mysql",
	}

	wrong := slices.DeleteFunc(slices.Sorted(maps.Keys(drivers)), func(databaseURL string) bool {
		return strings.Contains(openError(t, databaseURL), "import the "+drivers[databaseURL]+" driver")
	})

	if len(wrong) > 0 {
		t.Errorf("Open did not ask for the driver of %v", wrong)
	}
}

func TestOpenNeedsAURLOfAKnownDatabase(t *testing.T) {
	messages := map[string]string{
		"oracle://localhost/shop": `not "oracle:"`, "storage/database.sqlite": `not ":"`, "::": "is not a URL",
	}

	wrong := slices.DeleteFunc(slices.Sorted(maps.Keys(messages)), func(databaseURL string) bool {
		return strings.Contains(openError(t, databaseURL), messages[databaseURL])
	})

	if len(wrong) > 0 {
		t.Errorf("Open did not refuse %v with its message", wrong)
	}
}

func TestMigrateURLOpensAppliesAndCloses(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "0001_create_users.sql", createUsers)
	databaseURL := "sqlite:" + filepath.Join(t.TempDir(), "database.sqlite")

	applied, err := database.MigrateURL(t.Context(), databaseURL, dir)
	_, refused := database.MigrateURL(t.Context(), "oracle://localhost/shop", dir)

	got := []any{applied, err, refused != nil}

	if !reflect.DeepEqual(got, []any{[]string{"0001_create_users.sql"}, nil, true}) {
		t.Errorf("applied, error, oracle refused = %v", got)
	}
}

func TestOpenChecksThatTheDatabaseAnswers(t *testing.T) {
	databaseURL := "sqlite:" + filepath.Join(t.TempDir(), "missing", "database.sqlite")

	if _, _, err := database.Open(t.Context(), databaseURL); err == nil ||
		!strings.Contains(err.Error(), "does not answer") {
		t.Errorf("Open(%s) = %v, want the error of the database", databaseURL, err)
	}
}

func TestAWrongURLNeverShowsItsPassword(t *testing.T) {
	urls := []string{"postgres://ada:pa%55zz%@db/shop", "mysql://ada:pa%55zz@db:33a/shop", "postgres://ada:55zz/x@db/shop"}

	shown := slices.DeleteFunc(urls, func(databaseURL string) bool {
		return !strings.Contains(openError(t, databaseURL), "55zz")
	})

	if len(shown) > 0 {
		t.Errorf("the error of %q shows the password", shown)
	}
}
