package orbel_test

import (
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

	if _, err := database.Migrate(t.Context(), app.DB(), app.Dialect(), migrations); err != nil {
		t.Fatal(err)
	}
}

func TestTheSQLStorageServesTheSameAPI(t *testing.T) {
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
	want(t, client.Post("/v1/users", orbel.JSON{"email": "alan@example.com", "name": "Alan"}), http.StatusCreated)
	want(
		t,
		client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Other"}),
		http.StatusUnprocessableEntity,
	)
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
