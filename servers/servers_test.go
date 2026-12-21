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
	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/nullable"
	"github.com/orbelhq/go-framework/store"
)

// createProducts is the table of the tests on each server, with a UNIQUE name.
var createProducts = map[string]string{
	"postgres": "CREATE TABLE products (id SERIAL PRIMARY KEY, name VARCHAR(80) NOT NULL UNIQUE, online BOOLEAN, " +
		"tags TEXT, seat TEXT, rank INTEGER);",
	"mysql": "CREATE TABLE products (id INT AUTO_INCREMENT PRIMARY KEY, name VARCHAR(80) NOT NULL UNIQUE, " +
		"online BOOLEAN, tags TEXT, seat TEXT, `rank` INTEGER);",
}

type Product struct {
	ID     int      `json:"id"`
	Name   string   `json:"name"`
	Online bool     `json:"online"`
	Tags   []string `json:"tags"`
	Seat   *string  `json:"seat"`
	Rank   int      `json:"rank"`
}

type newProduct struct {
	Name   string   `json:"name"`
	Online bool     `json:"online"`
	Tags   []string `json:"tags"`
	Seat   *string  `json:"seat"`
	Rank   int      `json:"rank"`
}

type changeProduct struct {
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

	for _, table := range []string{"products", "half_done", "migrations"} {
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
	dir := migrations(t, map[string]string{"0001_create_items.sql": createProducts[dialect.Name()]})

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
		"0001_create_items.sql": createProducts[dialect.Name()],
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

// productTable migrates the table products on the server and returns a store of it.
func productTable(t *testing.T) *store.Table[Product] {
	t.Helper()

	db, dialect := server(t)
	dir := migrations(t, map[string]string{"0001_items.sql": createProducts[dialect.Name()]})

	if _, err := database.Migrate(t.Context(), db, dialect, dir); err != nil {
		t.Fatal(err)
	}

	return store.NewTable[Product](store.NewSQLStorage(db, dialect))
}

func TestTheStoreKeepsEveryType(t *testing.T) {
	products := productTable(t)
	seat := "A1"
	tags := []string{"live", "night"}

	created, err := products.Create(t.Context(), newProduct{Name: "Jazz", Online: true, Tags: tags, Seat: &seat, Rank: 2})
	if want := (Product{ID: 1, Name: "Jazz", Online: true, Tags: tags, Seat: &seat, Rank: 2}); err != nil ||
		!reflect.DeepEqual(created, want) {
		t.Errorf("Create = %+v, %v, want %+v", created, err, want)
	}

	cleared, err := products.Update(t.Context(), 1, changeProduct{Seat: nullable.Value[string]{Set: true}})
	if err != nil || cleared.Seat != nil || cleared.Tags == nil {
		t.Errorf("Update(seat null) = %+v, %v, want no seat and the tags kept", cleared, err)
	}

	if _, err := products.Find(t.Context(), 1<<40); err == nil {
		t.Error("Get found an id larger than its column")
	}
}

func TestTheStoreAnswersAConflictOnAUniqueColumn(t *testing.T) {
	products := productTable(t)

	for _, name := range []string{"Jazz", "Blues"} {
		if _, err := products.Create(t.Context(), newProduct{Name: name}); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := products.Create(t.Context(), newProduct{Name: "Jazz"}); !errors.Is(err, store.ErrConflict) {
		t.Errorf("Create of a taken name = %v, want ErrConflict", err)
	}

	jazz := "Jazz"

	if _, err := products.Update(t.Context(), 2, changeProduct{Name: &jazz}); !errors.Is(err, store.ErrConflict) {
		t.Errorf("Update to a taken name = %v, want ErrConflict", err)
	}
}

func TestASortedListBreaksTiesByID(t *testing.T) {
	products := productTable(t)

	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		if _, err := products.Create(t.Context(), newProduct{Name: name, Rank: 1}); err != nil {
			t.Fatal(err)
		}
	}

	var ids []int

	for number := 1; number <= 3; number++ {
		page, err := products.Paginate(t.Context(), store.PageRequest{Number: number, Size: 2}, nil, store.SortBy("-rank"))
		if err != nil {
			t.Fatal(err)
		}

		for _, product := range page.Entries {
			ids = append(ids, product.ID)
		}
	}

	if want := []int{1, 2, 3, 4, 5, 6}; !reflect.DeepEqual(ids, want) {
		t.Errorf("the pages sorted by -rank hold %v, want %v", ids, want)
	}
}
