package orbel_test

import (
	"net/http"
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

	t.Setenv("DATABASE_URL", "sqlite:"+filepath.Join(dir, "database.sqlite"))
	t.Setenv("STORAGE_DRIVER", "database")

	app := built(t, orbel.New)

	if _, err := database.Migrate(t.Context(), app.DB, app.Dialect, migrations); err != nil {
		t.Fatal(err)
	}
}

func TestTheSQLStorageServesTheSameAPI(t *testing.T) {
	useSQLite(t)
	client := orbeltest.New(t, api)
	ada := map[string]any{"id": 1, "email": "ada@example.com", "name": "Ada"}

	want(t, client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"}), http.StatusCreated, header("Location", "/v1/users/1"), body("data", ada))
	want(t, client.Post("/v1/users", orbel.JSON{"email": "alan@example.com", "name": "Alan"}), http.StatusCreated)
	want(t, client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Other"}), http.StatusUnprocessableEntity)
	want(t, client.Get("/v1/users?sort=-id"), 0, body("data.0.name", "Alan"), body("meta.total", 2))
	want(t, client.Get("/v1/users?name=Ada"), 0, body("data", []any{ada}))
	want(t, client.Get("/v1/users?page=2&per_page=1"), 0, body("data.0.name", "Alan"))
	want(t, client.Patch("/v1/users/1", orbel.JSON{"name": "Ada L."}), http.StatusOK, body("data.name", "Ada L."))
	want(t, client.Patch("/v1/users/1", orbel.JSON{}), http.StatusOK, body("data.name", "Ada L."))
	want(t, client.Delete("/v1/users/1"), http.StatusNoContent)
	want(t, client.Get("/v1/users/1"), http.StatusNotFound)
	want(t, client.Delete("/v1/users/1"), http.StatusNotFound)
	want(t, client.Patch("/v1/users/1", orbel.JSON{"name": "Nobody"}), http.StatusNotFound)
}

func TestTheSQLStorageRejectsAnUnknownColumn(t *testing.T) {
	useSQLite(t)
	table := built(t, orbel.New).Storage.Table("users")

	if _, err := table.Insert(t.Context(), data.Row{"bad name": 1}); err == nil {
		t.Error("an invalid column was inserted")
	}

	if _, err := table.Paginate(t.Context(), data.Page{Number: 1, Size: 1}, map[string]any{"sort": "-1"}); err == nil {
		t.Error("an invalid column was sorted")
	}

	if _, err := table.Paginate(t.Context(), data.Page{Number: 1, Size: 1}, map[string]any{"bad name": 1}); err == nil {
		t.Error("an invalid column was filtered")
	}

	if _, err := table.Update(t.Context(), 1, data.Row{"missing": 1}); err == nil {
		t.Error("a missing column was updated")
	}

	if _, err := built(t, orbel.New).Storage.Table("posts").Delete(t.Context(), 1); err == nil {
		t.Error("a missing table was deleted from")
	}
}

func TestTheDatabaseNeedsAKnownConnection(t *testing.T) {
	t.Setenv("STORAGE_DRIVER", "database")
	assertNewFails(t, "orbel: STORAGE_DRIVER=database needs DATABASE_URL")
	t.Setenv("DATABASE_URL", "oracle://localhost/shop")
	assertNewFails(t, `orbel: DATABASE_URL starts with sqlite:, postgres:// or mysql://, not "oracle:"`)
}

func TestAWrongSettingIsAnError(t *testing.T) {
	t.Setenv("LOG_LEVEL", "loud")
	assertNewFails(t, `orbel: unknown LOG_LEVEL "loud": use debug, info, warn or error`)
	t.Setenv("LOG_LEVEL", "info")
	t.Setenv("SESSION_LIFETIME", "two hours")
	assertNewFails(t, `orbel: SESSION_LIFETIME must be an integer, not "two hours"`)

	for _, lifetime := range []string{"0", "-60"} {
		t.Setenv("SESSION_LIFETIME", lifetime)
		assertNewFails(t, "orbel: SESSION_LIFETIME must be 1 second or more, not "+lifetime)
	}
}

func assertNewFails(t *testing.T, message string) {
	t.Helper()

	if app, err := orbel.New(); app != nil || err == nil || err.Error() != message {
		t.Errorf("orbel.New() = %v, %v, want the error %q", app, err, message)
	}
}
