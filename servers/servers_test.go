// Package servers_test runs the SQL storage and the migrations on a real PostgreSQL or MySQL server, from
// DATABASE_URL: the other tests use SQLite. It is a module of its own, so that the drivers stay out of the go.mod of
// the core.
package servers_test

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/nullable"
)

// createItems is the table of the tests on each server, with a UNIQUE name.
var createItems = map[string]string{
	"postgres": "CREATE TABLE items (id SERIAL PRIMARY KEY, name VARCHAR(80) NOT NULL UNIQUE, online BOOLEAN, " +
		"tags TEXT, seat TEXT, rank INTEGER);",
	"mysql": "CREATE TABLE items (id INT AUTO_INCREMENT PRIMARY KEY, name VARCHAR(80) NOT NULL UNIQUE, " +
		"online BOOLEAN, tags TEXT, seat TEXT, `rank` INTEGER);",
}

type Item struct {
	ID     int      `json:"id"`
	Name   string   `json:"name"`
	Online bool     `json:"online"`
	Tags   []string `json:"tags"`
	Seat   *string  `json:"seat"`
	Rank   int      `json:"rank"`
}

type newItem struct {
	Name   string   `json:"name"`
	Online bool     `json:"online"`
	Tags   []string `json:"tags"`
	Seat   *string  `json:"seat"`
	Rank   int      `json:"rank"`
}

type changeItem struct {
	Name *string                `json:"name,omitempty"`
	Seat nullable.Value[string] `json:"seat,omitzero"`
}

// server opens DATABASE_URL with the tables of a previous run dropped, or skips the test without it.
func server(t *testing.T) (*sql.DB, database.Dialect) {
	t.Helper()

	address := os.Getenv("DATABASE_URL")
	if address == "" {
		t.Skip("DATABASE_URL names no PostgreSQL or MySQL server")
	}

	db, dialect, err := database.OpenForMigrations(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	for _, table := range []string{"items", "half_done", "migrations"} {
		if _, err := db.ExecContext(t.Context(), "DROP TABLE IF EXISTS "+table); err != nil {
			t.Fatal(err)
		}
	}

	return db, dialect
}

func migrations(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()

	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

func TestTheMigrationsApplyOnce(t *testing.T) {
	db, dialect := server(t)
	dir := migrations(t, map[string]string{"0001_create_items.sql": createItems[dialect.Name()]})

	if applied, err := database.Migrate(t.Context(), db, dialect, dir); err != nil || len(applied) != 1 {
		t.Fatalf("Migrate = %v, %v, want 0001 applied", applied, err)
	}

	if applied, err := database.Migrate(t.Context(), db, dialect, dir); err != nil || len(applied) != 0 {
		t.Errorf("a second Migrate = %v, %v, want nothing", applied, err)
	}
}

func TestAFailingMigrationIsNotRecorded(t *testing.T) {
	db, dialect := server(t)
	dir := migrations(t, map[string]string{
		"0001_create_items.sql": createItems[dialect.Name()],
		"0002_broken.sql":       "CREATE TABLE half_done (id INTEGER);\nINSERT INTO nowhere VALUES (1);\n",
	})

	_, err := database.Migrate(t.Context(), db, dialect, dir)
	if err == nil {
		t.Fatal("a migration that fails was applied")
	}

	// MySQL commits a CREATE at once, even in a transaction: the error says so.
	if (dialect == database.MySQL) != strings.Contains(err.Error(), "MySQL committed") {
		t.Errorf("Migrate on %s = %v", dialect.Name(), err)
	}

	status, err := database.Status(t.Context(), db, dir)
	if err != nil || len(status) != 2 || status[0].AppliedAt == "" || status[1].AppliedAt != "" {
		t.Errorf("Status = %+v, %v, want 0001 applied and 0002 pending", status, err)
	}
}

// itemStore migrates the table items on the server and returns a store of it.
func itemStore(t *testing.T) *data.Store[Item] {
	t.Helper()

	db, dialect := server(t)
	dir := migrations(t, map[string]string{"0001_items.sql": createItems[dialect.Name()]})

	if _, err := database.Migrate(t.Context(), db, dialect, dir); err != nil {
		t.Fatal(err)
	}

	return data.NewStore[Item](data.NewSQLStorage(db, dialect))
}

func TestTheStoreKeepsEveryType(t *testing.T) {
	items := itemStore(t)
	seat := "A1"
	tags := []string{"live", "night"}

	created, err := items.Create(t.Context(), newItem{Name: "Jazz", Online: true, Tags: tags, Seat: &seat, Rank: 2})
	if want := (Item{ID: 1, Name: "Jazz", Online: true, Tags: tags, Seat: &seat, Rank: 2}); err != nil ||
		!reflect.DeepEqual(created, want) {
		t.Errorf("Create = %+v, %v, want %+v", created, err, want)
	}

	cleared, err := items.Update(t.Context(), 1, changeItem{Seat: nullable.Value[string]{Set: true}})
	if err != nil || cleared.Seat != nil || cleared.Tags == nil {
		t.Errorf("Update(seat null) = %+v, %v, want no seat and the tags kept", cleared, err)
	}

	if _, err := items.Find(t.Context(), 1<<40); err == nil {
		t.Error("Get found an id larger than its column")
	}
}

func TestTheStoreAnswersAConflictOnAUniqueColumn(t *testing.T) {
	items := itemStore(t)

	for _, name := range []string{"Jazz", "Blues"} {
		if _, err := items.Create(t.Context(), newItem{Name: name}); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := items.Create(t.Context(), newItem{Name: "Jazz"}); !errors.Is(err, data.ErrConflict) {
		t.Errorf("Create of a taken name = %v, want ErrConflict", err)
	}

	jazz := "Jazz"

	if _, err := items.Update(t.Context(), 2, changeItem{Name: &jazz}); !errors.Is(err, data.ErrConflict) {
		t.Errorf("Update to a taken name = %v, want ErrConflict", err)
	}
}

func TestASortedListBreaksTiesByID(t *testing.T) {
	items := itemStore(t)

	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		if _, err := items.Create(t.Context(), newItem{Name: name, Rank: 1}); err != nil {
			t.Fatal(err)
		}
	}

	var ids []int

	for number := 1; number <= 3; number++ {
		page, err := items.Paginate(t.Context(), data.PageRequest{Number: number, Size: 2}, nil, data.SortBy("-rank"))
		if err != nil {
			t.Fatal(err)
		}

		for _, item := range page.Items {
			ids = append(ids, item.ID)
		}
	}

	if want := []int{1, 2, 3, 4, 5, 6}; !reflect.DeepEqual(ids, want) {
		t.Errorf("the pages sorted by -rank hold %v, want %v", ids, want)
	}
}
