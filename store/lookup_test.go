package store_test

import (
	"reflect"
	"testing"

	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/store"
)

// storages are a JSON storage and a SQLite one, for the tests that must hold on both.
func storages(t *testing.T) map[string]*store.Storage {
	t.Helper()

	return map[string]*store.Storage{
		"json": store.NewStorage(t.TempDir()), "sqlite": store.NewSQLStorage(sqlite(t), database.SQLite),
	}
}

func TestFindManyReadsTheModelsOfTheIdsThatExist(t *testing.T) {
	got := map[string][]any{}

	for name, storage := range storages(t) {
		got[name] = findMany(t, storage)
	}

	want := []any{map[int]string{1: "Dune", 3: "Ulysses"}, nil, 0, nil}
	if !reflect.DeepEqual(got, map[string][]any{"json": want, "sqlite": want}) {
		t.Errorf("FindMany(3, 1, 3, 9), error, FindMany(nil), error = %v, want %v", got, want)
	}
}

// findMany stores three books, then finds the ids 3, 1, 3 and 9, then none.
func findMany(t *testing.T, storage *store.Storage) []any {
	t.Helper()

	books := store.NewTable[Book](storage)
	create(t, books, titled("Dune", "Emma", "Ulysses")...)

	found, err := books.FindMany(t.Context(), []int{3, 1, 3, 9})
	none, noneErr := books.FindMany(t.Context(), nil)

	return []any{titlesByID(found), err, len(none), noneErr}
}

// titlesByID are the titles of the books, by id.
func titlesByID(books map[int]Book) map[int]string {
	titles := make(map[int]string, len(books))

	for id, book := range books {
		titles[id] = book.Title
	}

	return titles
}

func TestFindManyStopsOnAnError(t *testing.T) {
	db := sqlite(t)
	books := store.NewTable[Book](store.NewSQLStorage(db, database.SQLite))
	_ = db.Close()

	if found, err := books.FindMany(t.Context(), []int{1}); err == nil {
		t.Errorf("FindMany = %v, want the error of the database", found)
	}
}

func TestFindManyStopsOnARowThatDoesNotFitTheModel(t *testing.T) {
	storage := store.NewStorage(t.TempDir())

	if _, err := storage.Table("books").Insert(t.Context(), store.Row{"title": 7}); err != nil {
		t.Fatal(err)
	}

	if found, err := store.NewTable[Book](storage).FindMany(t.Context(), []int{1}); err == nil {
		t.Errorf("FindMany = %v, want the error of the title", found)
	}
}

func TestFirstFindsTheFirstMatchingModel(t *testing.T) {
	got := map[string][]any{}

	for name, storage := range storages(t) {
		got[name] = firstEmma(t, storage)
	}

	want := []any{3, true, nil, false, nil}
	if !reflect.DeepEqual(got, map[string][]any{"json": want, "sqlite": want}) {
		t.Errorf("First Emma id, found, error, then First Ulysses found, error = %v, want %v", got, want)
	}
}

// firstEmma stores Emma, Dune and Emma, then finds the last Emma, then a book that is not there.
func firstEmma(t *testing.T, storage *store.Storage) []any {
	t.Helper()

	books := store.NewTable[Book](storage)
	create(t, books, titled("Emma", "Dune", "Emma")...)

	emma, found, err := books.First(t.Context(), bookFilter{Title: "Emma"}, store.SortBy("-id"))
	_, missing, missingErr := books.First(t.Context(), bookFilter{Title: "Ulysses"})

	return []any{emma.ID, found, err, missing, missingErr}
}
