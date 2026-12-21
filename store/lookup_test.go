package store_test

import (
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
	for name, storage := range storages(t) {
		books := store.NewTable[Book](storage)

		for _, title := range []string{"Dune", "Emma", "Ulysses"} {
			if _, err := books.Create(t.Context(), Book{Title: title}); err != nil {
				t.Fatal(err)
			}
		}

		found, err := books.FindMany(t.Context(), []int{3, 1, 3, 9})
		if err != nil || len(found) != 2 || found[1].Title != "Dune" || found[3].Title != "Ulysses" {
			t.Errorf("%s: FindMany = %v, %v", name, found, err)
		}

		if none, err := books.FindMany(t.Context(), nil); err != nil || len(none) != 0 {
			t.Errorf("%s: FindMany(nil) = %v, %v", name, none, err)
		}
	}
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
	for name, storage := range storages(t) {
		books := store.NewTable[Book](storage)

		for _, title := range []string{"Emma", "Dune", "Emma"} {
			if _, err := books.Create(t.Context(), Book{Title: title}); err != nil {
				t.Fatal(err)
			}
		}

		book, found, err := books.First(t.Context(), bookFilter{Title: "Emma"}, store.SortBy("-id"))
		if err != nil || !found || book.ID != 3 {
			t.Errorf("%s: First = %v, %v, %v", name, book, found, err)
		}

		if book, found, err := books.First(t.Context(), bookFilter{Title: "Ulysses"}); err != nil || found {
			t.Errorf("%s: First = %v, %v, %v, want none", name, book, found, err)
		}
	}
}
