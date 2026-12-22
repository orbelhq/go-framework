package store_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/store"
)

func TestASQLTableReadsBytesAsText(t *testing.T) {
	db := sqlite(t)
	execute(t, db, "INSERT INTO books (title, cover) VALUES ('Dune', x'6f6b')")

	row, err := store.NewSQLStorage(db, database.SQLite).Table("books").Find(t.Context(), 1)
	if got := []any{row["cover"], err}; !reflect.DeepEqual(got, []any{"ok", nil}) {
		t.Errorf("cover, error = %v, want the cover as text", got)
	}
}

func TestASQLTableReportsTheErrorsOfItsDatabase(t *testing.T) {
	db := sqlite(t)
	books := store.NewSQLStorage(db, database.SQLite).Table("books")
	execute(t, db, "DROP TABLE books")

	errs := []error{
		errOf(books.Paginate(t.Context(), first, store.Query(nil, ""))),
		errOf(books.Insert(t.Context(), store.Row{"title": "Dune"})), errOf(books.Find(t.Context(), 1)),
	}
	if slices.Contains(errs, nil) {
		t.Errorf("Paginate, Insert and Find of a table that does not exist = %v, want each refused", errs)
	}
}

func TestOnMySQLTheIDIsTheLastInsertID(t *testing.T) {
	// SQLite answers the last insert id too: it stands in for MySQL, whose placeholders are the same.
	db := sqlite(t)
	books := store.NewSQLStorage(db, database.MySQL).Table("books")

	row, err := books.Insert(t.Context(), store.Row{"title": "Dune"})
	execute(t, db, "DROP TABLE books")

	got := []any{row["id"], err, errOf(books.Insert(t.Context(), store.Row{"title": "Emma"})) != nil}
	if !reflect.DeepEqual(got, []any{1, nil, true}) {
		t.Errorf("id, error, insert into a table that does not exist refused = %v, want 1, nil, true", got)
	}
}

func TestASQLTableFiltersAndCounts(t *testing.T) {
	books := store.NewSQLStorage(sqlite(t), database.SQLite).Table("books")
	insert(t, books, store.Row{"title": "Dune"}, store.Row{"title": "Emma"})

	all, err := books.Paginate(t.Context(), first, store.Query(nil, ""))
	emma, emmaErr := books.Paginate(t.Context(), first, store.Query(store.Row{"title": "Emma"}, ""))

	got := []any{all.Total, len(all.Entries), err, emma.Total, emma.Entries[0]["title"], emmaErr}
	if want := []any{2, 2, nil, 1, "Emma", nil}; !reflect.DeepEqual(got, want) {
		t.Errorf("total, books, error, then for Emma = %v, want %v", got, want)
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
	one := store.PageRequest{Number: 1, Size: 1}
	errs := []error{
		errOf(table.Insert(t.Context(), store.Row{"bad name": 1})),
		errOf(table.Paginate(t.Context(), one, store.Query(nil, "-1"))),
		errOf(table.Paginate(t.Context(), one, store.Query(store.Row{"bad name": 1}, ""))),
		errOf(table.Update(t.Context(), 1, store.Row{"missing": 1})),
		errOf(table.Update(t.Context(), 1, store.Row{"bad name": 1})),
	}

	if slices.Contains(errs, nil) {
		t.Errorf("insert, sort, filter and updates of invalid columns = %v, want each refused", errs)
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
