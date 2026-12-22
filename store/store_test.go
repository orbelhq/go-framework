package store_test

import (
	"database/sql"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/store"
	_ "modernc.org/sqlite"
)

type Book struct {
	ID    int     `json:"id"`
	Title string  `json:"title"`
	Price float64 `json:"price"`
}

type bookFilter struct {
	Title string  `json:"title,omitempty"`
	Price float64 `json:"price,omitempty"`
}

var first = store.PageRequest{Number: 1, Size: 10}

// sqlite opens a new SQLite database holding the table books, with a BLOB column cover.
func sqlite(t *testing.T) *sql.DB {
	t.Helper()

	db := openSQLite(t, "app.db")
	execute(t, db, "CREATE TABLE books (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT, price REAL, cover BLOB)")

	return db
}

func TestAStoreFiltersByADecimalAndSortsTiesByID(t *testing.T) {
	books := store.NewTable[Book](store.NewStorage(t.TempDir()))
	create(t, books, Book{Title: "Dune", Price: 9.5}, Book{Title: "Emma", Price: 9.5}, Book{Title: "Ulysses", Price: 12})

	page, err := books.Paginate(t.Context(), first, bookFilter{Price: 9.5}, store.SortBy("price"))
	all, allErr := books.Paginate(t.Context(), first, nil)

	got, want := []any{titlesOf(page.Entries), err, all.Total, allErr}, []any{[]string{"Dune", "Emma"}, nil, 3, nil}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("titles at 9.5, error, total, error = %v, want %v", got, want)
	}
}

func TestAStoreRefusesValuesThatAreNotAStruct(t *testing.T) {
	books := store.NewTable[Book](store.NewStorage(t.TempDir()))
	errs := []error{
		errOf(books.Paginate(t.Context(), first, "title")), errOf(books.Create(t.Context(), math.Inf(1))),
		errOf(books.Update(t.Context(), 1, math.Inf(1))),
	}

	if slices.Contains(errs, nil) {
		t.Errorf("Paginate by a string, Create and Update of +Inf = %v, want each refused", errs)
	}
}

func TestAStoreReportsARowThatDoesNotFitItsModel(t *testing.T) {
	storage := store.NewStorage(t.TempDir())
	insert(t, storage.Table("books"), store.Row{"title": 7})

	books := store.NewTable[Book](storage)
	errs := []error{
		errOf(books.Paginate(t.Context(), first, nil)), errOf(books.Create(t.Context(), store.Row{"title": 8})),
	}

	if slices.Contains(errs, nil) {
		t.Errorf("Paginate and Create of a number as a title = %v, want each refused", errs)
	}
}

func TestAStoreReportsTheErrorOfItsTable(t *testing.T) {
	books := store.NewTable[Book](store.NewSQLStorage(openSQLite(t, "empty.db"), database.SQLite))
	errs := []error{
		errOf(books.Paginate(t.Context(), first, nil)), errOf(books.Find(t.Context(), 1)),
		errOf(books.Update(t.Context(), 1, Book{Title: "Dune"})), books.Delete(t.Context(), 1),
	}

	if slices.Contains(errs, nil) {
		t.Errorf("Paginate, Find, Update and Delete of a table that does not exist = %v, want each refused", errs)
	}
}

func TestASeederStopsAtTheFirstRowItCannotInsert(t *testing.T) {
	seeder := store.NewSeeder(store.NewStorage(t.TempDir()))

	if err := seeder.Table(t.Context(), "books", 2, func(*store.Fake, int) any { return math.Inf(1) }); err == nil {
		t.Error("Table inserted +Inf")
	}

	if len(seeder.Counts()) != 0 {
		t.Errorf("counts = %v, want no row", seeder.Counts())
	}
}

func TestATableNameMustBeSnakeCase(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Table accepted the name Books")
		}
	}()

	store.NewStorage(t.TempDir()).Table("Books")
}

func TestUniqueReportsTheErrorOfItsTable(t *testing.T) {
	dir := t.TempDir()

	if err := os.Mkdir(filepath.Join(dir, "books.json"), 0o750); err != nil {
		t.Fatal(err)
	}

	if _, err := store.NewStorage(dir).Unique(t.Context(), "books", "title", "Dune", 0); err == nil {
		t.Error("Unique read a folder")
	}
}

func TestExistsFindsTheRowOfAnID(t *testing.T) {
	storage := store.NewStorage(t.TempDir())
	insert(t, storage.Table("books"), store.Row{"title": "Dune"})

	one, oneErr := storage.Exists(t.Context(), "books", 1)
	two, twoErr := storage.Exists(t.Context(), "books", 2)

	if got := []any{one, oneErr, two, twoErr}; !reflect.DeepEqual(got, []any{true, nil, false, nil}) {
		t.Errorf("Exists of 1, of 2 = %v, want true then false", got)
	}
}

func TestAStoreCannotChangeOrDeleteAMissingModel(t *testing.T) {
	books := store.NewTable[Book](store.NewStorage(t.TempDir()))

	if _, err := books.Update(t.Context(), 1, Book{Title: "Dune"}); !isNotFound(err) {
		t.Errorf("Update of a missing book = %v, want a *NotFoundError", err)
	}

	if err := books.Delete(t.Context(), 1); !isNotFound(err) {
		t.Errorf("Delete of a missing book = %v, want a *NotFoundError", err)
	}
}

func isNotFound(err error) bool {
	_, ok := errors.AsType[*store.NotFoundError](err)

	return ok
}

func TestAFieldHiddenFromJSONCannotBeSortedBy(t *testing.T) {
	type Account struct {
		ID    int    `json:"id"`
		Token string `json:"-"`
	}

	accounts := store.NewTable[Account](store.NewStorage(t.TempDir()))

	if _, err := accounts.Paginate(t.Context(), first, nil, store.SortBy("Token")); err == nil {
		t.Error("a sort on a field hidden from JSON passed")
	}
}

// authorSearch filters by a field that Book does not have.
type authorSearch struct {
	Author string `json:"author"`
}

func TestAStoreRefusesAFieldItsModelDoesNotHave(t *testing.T) {
	tables := map[string]*store.Table[Book]{
		"json": store.NewTable[Book](store.NewStorage(t.TempDir())),
		"sql":  store.NewTable[Book](store.NewSQLStorage(sqlite(t), database.SQLite)),
	}
	got := map[string][]any{}

	for name, books := range tables {
		got[name] = refusals(t, books)
	}

	if want := []any{true, true, nil}; !reflect.DeepEqual(got, map[string][]any{"json": want, "sql": want}) {
		t.Errorf("filter on a missing field refused, sort on a missing field refused, sort by id = %v", got)
	}
}

// refusals tells whether a filter and a sort on a missing field are refused, and the error of a sort by id.
func refusals(t *testing.T, books *store.Table[Book]) []any {
	t.Helper()

	return []any{
		errOf(books.Paginate(t.Context(), first, authorSearch{Author: "Herbert"})) != nil,
		errOf(books.Paginate(t.Context(), first, nil, store.SortBy("-rank"))) != nil,
		errOf(books.Paginate(t.Context(), first, nil, store.SortBy("-id"))),
	}
}
