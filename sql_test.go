package orbel_test

import (
	"os"
	"path/filepath"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/data"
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
	migrations := filepath.Join(dir, "migrations")

	if err := os.Mkdir(migrations, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(migrations, "0001_create_users.sql"), []byte(createUsers), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("DB_CONNECTION", "sqlite")
	t.Setenv("DB_DATABASE", filepath.Join(dir, "database.sqlite"))
	t.Setenv("STORAGE_DRIVER", "database")

	app := orbel.New()

	if _, err := database.Migrate(app.DB, app.Dialect, migrations); err != nil {
		t.Fatal(err)
	}
}

func TestTheSQLStorageServesTheSameAPI(t *testing.T) {
	useSQLite(t)
	client := orbeltest.New(t, api)
	ada := map[string]any{"id": 1, "email": "ada@example.com", "name": "Ada"}

	client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"}).
		AssertCreated().
		AssertHeader("Location", "/v1/users/1").
		AssertJSONPath("data", ada)
	client.Post("/v1/users", orbel.JSON{"email": "alan@example.com", "name": "Alan"}).AssertCreated()
	client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Other"}).AssertUnprocessable()
	client.Get("/v1/users?sort=-id").AssertJSONPath("data.0.name", "Alan").AssertJSONPath("meta.total", 2)
	client.Get("/v1/users?name=Ada").AssertJSONPath("data", []any{ada})
	client.Get("/v1/users?page=2&per_page=1").AssertJSONPath("data.0.name", "Alan")
	client.Patch("/v1/users/1", orbel.JSON{"name": "Ada L."}).AssertOk().AssertJSONPath("data.name", "Ada L.")
	client.Patch("/v1/users/1", orbel.JSON{}).AssertOk().AssertJSONPath("data.name", "Ada L.")
	client.Delete("/v1/users/1").AssertNoContent()
	client.Get("/v1/users/1").AssertNotFound()
	client.Delete("/v1/users/1").AssertNotFound()
	client.Patch("/v1/users/1", orbel.JSON{"name": "Nobody"}).AssertNotFound()
}

func TestTheSQLStorageRejectsAnUnknownColumn(t *testing.T) {
	useSQLite(t)
	table := orbel.New().Storage.Table("users")

	if _, err := table.Insert(data.Row{"bad name": 1}); err == nil {
		t.Error("an invalid column was inserted")
	}

	if _, err := table.Paginate(data.Page{Number: 1, Size: 1}, map[string]any{"sort": "-1"}); err == nil {
		t.Error("an invalid column was sorted")
	}

	if _, err := table.Paginate(data.Page{Number: 1, Size: 1}, map[string]any{"bad name": 1}); err == nil {
		t.Error("an invalid column was filtered")
	}

	if _, err := table.Update(1, data.Row{"missing": 1}); err == nil {
		t.Error("a missing column was updated")
	}

	if _, err := orbel.New().Storage.Table("posts").Delete(1); err == nil {
		t.Error("a missing table was deleted from")
	}
}

func TestTheDatabaseNeedsAKnownConnection(t *testing.T) {
	t.Setenv("STORAGE_DRIVER", "database")
	assertPanics(t, "orbel: STORAGE_DRIVER=database needs DB_CONNECTION")
	t.Setenv("DB_CONNECTION", "oracle")
	assertPanics(t, `orbel: unknown DB_CONNECTION "oracle": use sqlite, pgsql or mysql`)
}

func assertPanics(t *testing.T, message string) {
	t.Helper()

	defer func() {
		if got := recover(); got != message {
			t.Errorf("panic = %v, want %q", got, message)
		}
	}()

	orbel.New()
}
