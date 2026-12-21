package store_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/store"
)

func TestASQLTableReadsBytesAsText(t *testing.T) {
	db := sqlite(t)

	if _, err := db.ExecContext(t.Context(), "INSERT INTO books (title, cover) VALUES ('Dune', x'6f6b')"); err != nil {
		t.Fatal(err)
	}

	row, err := store.NewSQLStorage(db, database.SQLite).Table("books").Find(t.Context(), 1)
	if err != nil || row["cover"] != "ok" {
		t.Errorf("Find = %v, %v, want the cover as text", row, err)
	}
}

func TestASQLTableReportsTheErrorsOfItsDatabase(t *testing.T) {
	db := sqlite(t)
	books := store.NewSQLStorage(db, database.SQLite).Table("books")

	if _, err := db.ExecContext(t.Context(), "DROP TABLE books"); err != nil {
		t.Fatal(err)
	}

	if _, err := books.Paginate(t.Context(), first, store.Query(nil, "")); err == nil {
		t.Error("Paginate counted a table that does not exist")
	}

	if _, err := books.Insert(t.Context(), store.Row{"title": "Dune"}); err == nil {
		t.Error("Insert wrote into a table that does not exist")
	}

	if _, err := books.Find(t.Context(), 1); err == nil {
		t.Error("Find read a table that does not exist")
	}
}

func TestOnMySQLTheIDIsTheLastInsertID(t *testing.T) {
	// SQLite answers the last insert id too: it stands in for MySQL, whose placeholders are the same.
	db := sqlite(t)
	books := store.NewSQLStorage(db, database.MySQL).Table("books")

	row, err := books.Insert(t.Context(), store.Row{"title": "Dune"})
	if err != nil || row["id"] != 1 {
		t.Errorf("Insert = %v, %v, want id 1", row, err)
	}

	if _, err := db.ExecContext(t.Context(), "DROP TABLE books"); err != nil {
		t.Fatal(err)
	}

	if _, err := books.Insert(t.Context(), store.Row{"title": "Emma"}); err == nil {
		t.Error("Insert wrote into a table that does not exist")
	}
}

func TestASQLTableFiltersAndCounts(t *testing.T) {
	books := store.NewSQLStorage(sqlite(t), database.SQLite).Table("books")

	for _, title := range []string{"Dune", "Emma"} {
		if _, err := books.Insert(t.Context(), store.Row{"title": title}); err != nil {
			t.Fatal(err)
		}
	}

	all, err := books.Paginate(t.Context(), first, store.Query(nil, ""))
	if err != nil || all.Total != 2 || len(all.Entries) != 2 {
		t.Errorf("Paginate = %v, %v, want 2 books", all, err)
	}

	emma, err := books.Paginate(t.Context(), first, store.Query(store.Row{"title": "Emma"}, ""))
	if err != nil || emma.Total != 1 || emma.Entries[0]["title"] != "Emma" {
		t.Errorf("Paginate(title Emma) = %v, %v", emma, err)
	}
}

func TestASQLTableFindsNothingForAnUnknownID(t *testing.T) {
	books := store.NewSQLStorage(sqlite(t), database.SQLite).Table("books")

	if row, err := books.Find(t.Context(), 9); row != nil || err != nil {
		t.Errorf("Find(9) = %v, %v, want nothing", row, err)
	}
}

func TestTheSQLStorageRejectsAnUnknownColumn(t *testing.T) {
	table := store.NewSQLStorage(sqlite(t), database.SQLite).Table("books")

	if _, err := table.Insert(t.Context(), store.Row{"bad name": 1}); err == nil {
		t.Error("an invalid column was inserted")
	}

	if _, err := table.Paginate(t.Context(), store.PageRequest{Number: 1, Size: 1}, store.Query(nil, "-1")); err == nil {
		t.Error("an invalid column was sorted")
	}

	badName := store.Query(store.Row{"bad name": 1}, "")

	if _, err := table.Paginate(t.Context(), store.PageRequest{Number: 1, Size: 1}, badName); err == nil {
		t.Error("an invalid column was filtered")
	}

	if _, err := table.Update(t.Context(), 1, store.Row{"missing": 1}); err == nil {
		t.Error("a missing column was updated")
	}

	if _, err := table.Update(t.Context(), 1, store.Row{"bad name": 1}); err == nil {
		t.Error("an invalid column was updated")
	}
}

func TestTheSQLStorageReportsATableItCannotRead(t *testing.T) {
	db := sqlite(t)
	storage := store.NewSQLStorage(db, database.SQLite)

	// The rows of the view can be counted, but reading them overflows.
	view := "CREATE VIEW overflows AS SELECT 1 AS id, abs(-9223372036854775808) AS value"

	if _, err := db.ExecContext(t.Context(), view); err != nil {
		t.Fatal(err)
	}

	if _, err := storage.Table("overflows").Paginate(t.Context(), first, store.Query(nil, "")); err == nil {
		t.Error("rows that cannot be read were listed")
	}
}

func TestTheSQLStorageReportsADeleteFromAMissingTable(t *testing.T) {
	storage := store.NewSQLStorage(sqlite(t), database.SQLite)

	if _, err := storage.Table("posts").Delete(t.Context(), 1); err == nil {
		t.Error("a missing table was deleted from")
	}
}

func TestASQLTableQuotesItsName(t *testing.T) {
	db := sqlite(t)
	_, err := db.ExecContext(t.Context(), `CREATE TABLE "order" (id INTEGER PRIMARY KEY, name TEXT)`)
	orders := store.NewSQLStorage(db, database.SQLite).Table("order")
	row, insertErr := orders.Insert(t.Context(), store.Row{"name": "Ada"})
	found, findErr := orders.Find(t.Context(), 1)

	got := []any{row["id"], found["name"], errors.Join(err, insertErr, findErr)}

	if !reflect.DeepEqual(got, []any{1, "Ada", nil}) {
		t.Errorf("id, name, error = %v, want the row of the table named order", got)
	}
}
