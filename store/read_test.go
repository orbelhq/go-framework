package store_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/store"
)

func TestFirstReportsAFilterThatIsNotAStruct(t *testing.T) {
	books := store.NewTable[Book](store.NewStorage(t.TempDir()))

	if _, _, err := books.First(t.Context(), "Emma"); err == nil {
		t.Error("First accepted a string as filter")
	}
}

func TestFirstReportsTheErrorOfItsTable(t *testing.T) {
	db := sqlite(t)
	books := store.NewTable[Book](store.NewSQLStorage(db, database.SQLite))
	_, err := db.ExecContext(t.Context(), "DROP TABLE books")

	if _, _, readErr := books.First(t.Context(), nil); err != nil || readErr == nil {
		t.Errorf("First = %v after %v, want the error of a table that does not exist", readErr, err)
	}
}

func TestASeederRefusesARowThatIsNotAStruct(t *testing.T) {
	seeder := store.NewSeeder(store.NewStorage(t.TempDir()))
	err := seeder.Table(t.Context(), "books", 1, func(*store.Fake, int) any { return "Dune" })

	if err == nil || seeder.Counts()["books"] != 0 {
		t.Errorf("Table = %v, counts %v, want an error and no row", err, seeder.Counts())
	}
}

func TestASQLTableSortedByIDHasNoTieBreak(t *testing.T) {
	books := store.NewSQLStorage(sqlite(t), database.SQLite).Table("books")
	_, err := books.Insert(t.Context(), store.Row{"title": "Dune"})
	_, err2 := books.Insert(t.Context(), store.Row{"title": "Emma"})
	page, err3 := books.Paginate(t.Context(), first, store.Query(nil, "-id"))

	if err := errors.Join(err, err2, err3); err != nil || page.Entries[0]["title"] != "Emma" {
		t.Errorf("Paginate(-id) = %v, %v, want Emma first", page.Entries, err)
	}
}

func TestASQLTableSortsTiesByID(t *testing.T) {
	books := store.NewSQLStorage(sqlite(t), database.SQLite).Table("books")

	for _, title := range []string{"Dune", "Emma", "Dune"} {
		_, _ = books.Insert(t.Context(), store.Row{"title": title})
	}

	page, err := books.Paginate(t.Context(), first, store.Query(nil, "-title"))
	got := []any{page.Entries[0]["id"], page.Entries[1]["id"], page.Entries[2]["id"], err}

	if !reflect.DeepEqual(got, []any{2, 1, 3, nil}) {
		t.Errorf("Paginate(-title) ids, error = %v, want 2 1 3", got)
	}
}

func TestASeederReportsTheErrorOfItsTable(t *testing.T) {
	seeder := store.NewSeeder(store.NewSQLStorage(sqlite(t), database.SQLite))
	err := seeder.Table(t.Context(), "authors", 1, func(*store.Fake, int) any { return bookFilter{Title: "Dune"} })

	if err == nil || seeder.Counts()["authors"] != 0 {
		t.Errorf("Table = %v, counts %v, want the error of a table that does not exist", err, seeder.Counts())
	}
}
