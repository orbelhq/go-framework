package orbel_test

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/orbeltest"
	_ "modernc.org/sqlite"
)

const createUsers = "CREATE TABLE users " +
	"(id INTEGER PRIMARY KEY AUTOINCREMENT, email TEXT NOT NULL, name TEXT NOT NULL);"

// useSQLite stores the tables of the API in a new SQLite database holding the table users.
func useSQLite(t *testing.T) {
	t.Helper()

	dir := t.TempDir()
	migrations := usersMigration(t, dir)
	t.Setenv("DATABASE_URL", "sqlite:"+filepath.Join(dir, "database.sqlite"))
	t.Setenv("STORAGE_DRIVER", "database")

	app := built(t, orbel.New)
	if _, err := database.Migrate(t.Context(), app.DB(), app.Dialect(), migrations); err != nil {
		t.Fatal(err)
	}
}

// usersMigration writes the migration of the table users in a migrations folder of dir, and gives the folder.
func usersMigration(t *testing.T, dir string) string {
	t.Helper()

	migrations := filepath.Join(dir, "migrations")
	file := filepath.Join(migrations, "0001_create_users.sql")

	if err := errors.Join(os.Mkdir(migrations, 0o750), os.WriteFile(file, []byte(createUsers), 0o600)); err != nil {
		t.Fatal(err)
	}

	return migrations
}

// sqlUsers is a client of the API of the tests, stored in SQLite, where Ada is user 1 and Alan user 2.
func sqlUsers(t *testing.T) *orbeltest.Client {
	t.Helper()
	useSQLite(t)

	return withAdaAndAlan(t)
}

func TestTheSQLStorageCreatesAUserWithAUniqueEmail(t *testing.T) {
	useSQLite(t)

	client := orbeltest.New(t, api)
	ada := map[string]any{"id": 1, "email": "ada@example.com", "name": "Ada"}

	want(
		t,
		client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"}),
		http.StatusCreated,
		header("Location", "/v1/users/1"),
		body("data", ada),
	)
	want(
		t,
		client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Other"}),
		http.StatusUnprocessableEntity,
	)
	want(t, client.Get("/v1/users?name=Ada"), 0, body("data", []any{ada}))
}

func TestTheSQLStorageSortsAndPaginates(t *testing.T) {
	client := sqlUsers(t)

	want(t, client.Get("/v1/users?sort=-id"), 0, body("data.0.name", "Alan"), body("meta.total", 2))
	want(t, client.Get("/v1/users?page=2&per_page=1"), 0, body("data.0.name", "Alan"))
}

func TestTheSQLStorageChangesThenDeletesAUser(t *testing.T) {
	client := sqlUsers(t)

	want(t, client.Patch("/v1/users/1", orbel.JSON{"name": "Ada L."}), http.StatusOK, body("data.name", "Ada L."))
	want(t, client.Patch("/v1/users/1", orbel.JSON{}), http.StatusOK, body("data.name", "Ada L."))
	want(t, client.Delete("/v1/users/1"), http.StatusNoContent)
	want(t, client.Get("/v1/users/1"), http.StatusNotFound)
	want(t, client.Delete("/v1/users/1"), http.StatusNotFound)
	want(t, client.Patch("/v1/users/1", orbel.JSON{"name": "Nobody"}), http.StatusNotFound)
}

func TestTheSQLStorageRefusesToDeleteAUserThatARowNeeds(t *testing.T) {
	client := sqlUsers(t)
	executeSQL(t, "CREATE TABLE posts (id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users (id));"+
		"INSERT INTO posts (user_id) VALUES (1);")

	want(t, client.Delete("/v1/users/1"), http.StatusConflict)
	want(t, client.Delete("/v1/users/2"), http.StatusNoContent)
}

// executeSQL runs the script on the database of DATABASE_URL, which enforces its foreign keys by default.
func executeSQL(t *testing.T, script string) {
	t.Helper()

	db, _, err := database.Open(t.Context(), os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}

	_, err = db.ExecContext(t.Context(), script)
	if err := errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
}
