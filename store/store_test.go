package store_test

import (
	"database/sql"
	"errors"
	"math"
	"os"
	"path/filepath"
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

	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	create := "CREATE TABLE books (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT, price REAL, cover BLOB)"

	if _, err := db.ExecContext(t.Context(), create); err != nil {
		t.Fatal(err)
	}

	return db
}

func TestAStoreFiltersByADecimalAndSortsTiesByID(t *testing.T) {
	books := store.NewTable[Book](store.NewStorage(t.TempDir()))

	for _, title := range []string{"Dune", "Emma", "Ulysses"} {
		price := 9.5

		if title == "Ulysses" {
			price = 12
		}

		if _, err := books.Create(t.Context(), Book{Title: title, Price: price}); err != nil {
			t.Fatal(err)
		}
	}

	page, err := books.Paginate(t.Context(), first, bookFilter{Price: 9.5}, store.SortBy("price"))
	if err != nil || len(page.Entries) != 2 || page.Entries[0].Title != "Dune" || page.Entries[1].Title != "Emma" {
		t.Errorf("Paginate(price 9.5) = %+v, %v, want Dune then Emma", page.Entries, err)
	}

	all, err := books.Paginate(t.Context(), first, nil)
	if err != nil || all.Total != 3 {
		t.Errorf("Paginate(nil) = %d books, %v, want 3", all.Total, err)
	}
}

func TestAStoreRefusesValuesThatAreNotAStruct(t *testing.T) {
	books := store.NewTable[Book](store.NewStorage(t.TempDir()))

	if _, err := books.Paginate(t.Context(), first, "title"); err == nil {
		t.Error("Paginate accepted a string as filter")
	}

	if _, err := books.Create(t.Context(), math.Inf(1)); err == nil {
		t.Error("Create accepted +Inf as values")
	}

	if _, err := books.Update(t.Context(), 1, math.Inf(1)); err == nil {
		t.Error("Update accepted +Inf as values")
	}
}

func TestAStoreReportsARowThatDoesNotFitItsModel(t *testing.T) {
	storage := store.NewStorage(t.TempDir())

	if _, err := storage.Table("books").Insert(t.Context(), store.Row{"title": 7}); err != nil {
		t.Fatal(err)
	}

	books := store.NewTable[Book](storage)

	if _, err := books.Paginate(t.Context(), first, nil); err == nil {
		t.Error("Paginate hydrated a number into a string")
	}

	if _, err := books.Create(t.Context(), store.Row{"title": 8}); err == nil {
		t.Error("Create hydrated a number into a string")
	}
}

func TestAStoreReportsTheErrorOfItsTable(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "empty.db"))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	books := store.NewTable[Book](store.NewSQLStorage(db, database.SQLite))

	if _, err := books.Paginate(t.Context(), first, nil); err == nil {
		t.Error("Paginate read a table that does not exist")
	}

	if _, err := books.Find(t.Context(), 1); err == nil {
		t.Error("Get read a table that does not exist")
	}

	if _, err := books.Update(t.Context(), 1, Book{Title: "Dune"}); err == nil {
		t.Error("Update wrote a table that does not exist")
	}

	if err := books.Delete(t.Context(), 1); err == nil {
		t.Error("Delete wrote a table that does not exist")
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

	if _, err := storage.Table("books").Insert(t.Context(), store.Row{"title": "Dune"}); err != nil {
		t.Fatal(err)
	}

	for id, want := range map[int]bool{1: true, 2: false} {
		if found, err := storage.Exists(t.Context(), "books", id); err != nil || found != want {
			t.Errorf("Exists(books, %d) = %v, %v, want %v", id, found, err, want)
		}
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

func TestAStoreRefusesAFieldItsModelDoesNotHave(t *testing.T) {
	type search struct {
		Author string `json:"author"`
	}

	for name, books := range map[string]*store.Table[Book]{
		"json": store.NewTable[Book](store.NewStorage(t.TempDir())),
		"sql":  store.NewTable[Book](store.NewSQLStorage(sqlite(t), database.SQLite)),
	} {
		if _, err := books.Paginate(t.Context(), first, search{Author: "Herbert"}); err == nil {
			t.Errorf("%s: a filter on a missing field passed", name)
		}

		if _, err := books.Paginate(t.Context(), first, nil, store.SortBy("-rank")); err == nil {
			t.Errorf("%s: a sort on a missing field passed", name)
		}

		if _, err := books.Paginate(t.Context(), first, nil, store.SortBy("-id")); err != nil {
			t.Errorf("%s: a sort by id = %v", name, err)
		}
	}
}
