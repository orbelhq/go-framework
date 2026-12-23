// Package servers_test runs the SQL storage and the migrations on a real PostgreSQL or MySQL server, from
// DATABASE_URL: the other tests use SQLite. It is a module of its own, so that the drivers stay out of the go.mod of
// the core.
package servers_test

import (
	"context"
	"errors"
	"math"
	"os"
	"reflect"
	"slices"
	"testing"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/orbelhq/go-framework/v2/database"
	"github.com/orbelhq/go-framework/v2/domain"
	"github.com/orbelhq/go-framework/v2/nullable"
	"github.com/orbelhq/go-framework/v2/store"
)

// createProducts is the table of the tests on each server, with a UNIQUE name.
var createProducts = map[string]string{
	"postgres": "CREATE TABLE products (id SERIAL PRIMARY KEY, name VARCHAR(80) NOT NULL UNIQUE, online BOOLEAN, " +
		"tags TEXT, seat TEXT, rank INTEGER, price NUMERIC(12, 2), stock NUMERIC(12, 0), serial NUMERIC(20, 0));",
	"mysql": "CREATE TABLE products (id INT AUTO_INCREMENT PRIMARY KEY, name VARCHAR(80) NOT NULL UNIQUE, " +
		"online BOOLEAN, tags TEXT, seat TEXT, `rank` INTEGER, price DECIMAL(12, 2), stock DECIMAL(12, 0), " +
		"serial BIGINT UNSIGNED);",
}

// createReviews is a table whose rows refer to a product.
var createReviews = map[string]string{
	"postgres": "CREATE TABLE reviews (id SERIAL PRIMARY KEY, product_id INTEGER REFERENCES products (id));",
	"mysql": "CREATE TABLE reviews (id INT AUTO_INCREMENT PRIMARY KEY, product_id INT, " +
		"FOREIGN KEY (product_id) REFERENCES products (id));",
}

type Product struct {
	ID     int      `json:"id"`
	Name   string   `json:"name" store:"unique"`
	Online bool     `json:"online"`
	Tags   []string `json:"tags"`
	Seat   *string  `json:"seat"`
	Rank   int      `json:"rank"`
	Price  float64  `json:"price"`
	Stock  int      `json:"stock"`
	Serial uint64   `json:"serial"`
}

type newProduct struct {
	Name   string   `json:"name"`
	Online bool     `json:"online"`
	Tags   []string `json:"tags"`
	Seat   *string  `json:"seat"`
	Rank   int      `json:"rank"`
	Price  float64  `json:"price"`
	Stock  int      `json:"stock"`
	Serial uint64   `json:"serial"`
}

// Review is a row that refers to a product.
type Review struct {
	ID        int `json:"id"`
	ProductID int `json:"product_id"`
}

type changeProduct struct {
	Name *string                `json:"name,omitempty"`
	Seat nullable.Value[string] `json:"seat,omitzero"`
}

// server opens DATABASE_URL with the tables of a previous run dropped, or skips the test without it.
func server(t *testing.T) *database.DB {
	t.Helper()

	address := os.Getenv("DATABASE_URL")
	if address == "" {
		t.Skip("DATABASE_URL names no PostgreSQL or MySQL server")
	}

	db := openServer(t, address)
	dropTables(t, db)

	return db
}

// openServer opens the database server at the address, until the end of the test.
func openServer(t *testing.T, address string) *database.DB {
	t.Helper()

	db, err := database.OpenForMigrations(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	return db
}

// dropTables drops the tables that a previous run left.
func dropTables(t *testing.T, db *database.DB) {
	t.Helper()

	var errs []error
	for _, table := range []string{"reviews", "products", "shipments", "counters", "half_done", "migrations"} {
		_, err := db.ExecContext(t.Context(), "DROP TABLE IF EXISTS "+table)
		errs = append(errs, err)
	}

	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

// productTable migrates the table products on the server and returns a store of it.
func productTable(t *testing.T) *store.Table[Product] {
	t.Helper()

	return store.NewTable[Product](serverStorage(t))
}

// serverStorage is the storage of the server, with the tables of the products and of their reviews.
func serverStorage(t *testing.T) *store.Storage {
	t.Helper()

	return store.New(serverDB(t))
}

// serverDB is the server with the tables of the products and of their reviews.
func serverDB(t *testing.T) *database.DB {
	t.Helper()

	db := server(t)
	dir := migrations(t, map[string]string{
		"0001_items.sql": createProducts[db.Dialect.Name()], "0002_reviews.sql": createReviews[db.Dialect.Name()],
	})

	if _, err := database.Migrate(t.Context(), db, dir); err != nil {
		t.Fatal(err)
	}

	return db
}

// createAll creates the products, and stops the test on an error.
func createAll(t *testing.T, products *store.Table[Product], entries ...newProduct) {
	t.Helper()

	var errs []error
	for _, entry := range entries {
		_, err := products.Create(t.Context(), entry)
		errs = append(errs, err)
	}

	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

func TestTheStoreKeepsEveryType(t *testing.T) {
	products := productTable(t)
	seat := "A1"
	tags := []string{"live", "night"}

	created, err := products.Create(t.Context(), newProduct{
		Name: "Jazz", Online: true, Tags: tags, Seat: &seat, Rank: 2, Price: 12.5, Stock: 7, Serial: math.MaxUint64,
	})
	want := Product{
		ID: 1, Name: "Jazz", Online: true, Tags: tags, Seat: &seat, Rank: 2, Price: 12.5, Stock: 7, Serial: math.MaxUint64,
	}
	if err != nil || !reflect.DeepEqual(created, want) {
		t.Errorf("Create = %+v, %v, want %+v", created, err, want)
	}
}

func TestTheStoreClearsANullableColumn(t *testing.T) {
	products := productTable(t)
	createAll(t, products, newProduct{Name: "Jazz", Tags: []string{"live"}, Seat: new("A1")})
	cleared, updateErr := products.Update(t.Context(), 1, changeProduct{Seat: nullable.Value[string]{Set: true}})
	_, findErr := products.Find(t.Context(), 1<<40)

	// The seat is cleared and the tags kept; an id larger than its column is found nowhere.
	if got := []any{updateErr, cleared.Seat, cleared.Tags, findErr != nil}; !reflect.DeepEqual(
		got, []any{nil, (*string)(nil), []string{"live"}, true},
	) {
		t.Errorf("Update(seat null) error, seat, tags, Find failed = %v", got)
	}
}

func TestATakenValueNamesItsField(t *testing.T) {
	products := productTable(t)
	createAll(t, products, newProduct{Name: "Jazz"}, newProduct{Name: "Blues"})
	_, createErr := products.Create(t.Context(), newProduct{Name: "Jazz"})
	_, updateErr := products.Update(t.Context(), 2, changeProduct{Name: new("Jazz")})

	for _, err := range []error{createErr, updateErr} {
		if taken, ok := errors.AsType[*domain.TakenError](err); !ok || taken.Field != "name" {
			t.Errorf("a taken name = %v, want the taken field", err)
		}
	}
}

func TestOfTwoCreationsOfAUniqueValueAtOnceOneNamesItsField(t *testing.T) {
	products := productTable(t)
	errs := atOnce(func() error {
		_, err := products.Create(context.WithoutCancel(t.Context()), newProduct{Name: "Jazz"})

		return err
	})

	taken := slices.DeleteFunc(errs, func(err error) bool {
		_, ok := errors.AsType[*domain.TakenError](err)

		return !ok
	})

	if len(taken) != cap(errs)-1 {
		t.Errorf("%d of %d creations named the taken field, want all but one", len(taken), cap(errs))
	}
}

func TestASortedListBreaksTiesByID(t *testing.T) {
	products := productTable(t)
	createAll(t, products, ranked("a"), ranked("b"), ranked("c"), ranked("d"), ranked("e"), ranked("f"))
	ids := slices.Concat(pageIDs(t, products, 1), pageIDs(t, products, 2), pageIDs(t, products, 3))

	if want := []int{1, 2, 3, 4, 5, 6}; !slices.Equal(ids, want) {
		t.Errorf("the pages sorted by -rank hold %v, want %v", ids, want)
	}
}

// ranked is a product of the name and rank 1.
func ranked(name string) newProduct {
	return newProduct{Name: name, Rank: 1}
}

// pageIDs are the ids on a page of two products sorted by -rank.
func pageIDs(t *testing.T, products *store.Table[Product], number int) []int {
	t.Helper()

	page, err := products.Paginate(t.Context(), store.PageRequest{Number: number, Size: 2}, nil, store.SortBy("-rank"))
	if err != nil {
		t.Fatal(err)
	}

	ids := make([]int, 0, len(page.Entries))
	for _, product := range page.Entries {
		ids = append(ids, product.ID)
	}

	return ids
}

func TestTheStoreFiltersAnIntegerBeyondAnIntExactly(t *testing.T) {
	products := productTable(t)
	createAll(t, products, newProduct{Name: "Jazz", Serial: math.MaxUint64}, newProduct{Name: "Blues",
		Serial: math.MaxUint64 - 1})

	match, _, err := products.First(t.Context(), struct {
		Serial uint64 `json:"serial"`
	}{math.MaxUint64 - 1})
	if err != nil || match.Name != "Blues" {
		t.Errorf("First(serial = the largest uint64 less one) = %v %v, want Blues", match, err)
	}
}
