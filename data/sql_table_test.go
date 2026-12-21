package data_test

import (
	"testing"

	"github.com/orbelhq/go-framework/data"
)

func TestASQLTableReadsBytesAsText(t *testing.T) {
	db := sqlite(t)

	if _, err := db.ExecContext(t.Context(), "INSERT INTO books (title, cover) VALUES ('Dune', x'6f6b')"); err != nil {
		t.Fatal(err)
	}

	row, err := data.NewSQLStorage(db, "sqlite").Table("books").Find(t.Context(), 1)
	if err != nil || row["cover"] != "ok" {
		t.Errorf("Find = %v, %v, want the cover as text", row, err)
	}
}

func TestASQLTableReportsTheErrorsOfItsDatabase(t *testing.T) {
	db := sqlite(t)
	books := data.NewSQLStorage(db, "sqlite").Table("books")

	if _, err := db.ExecContext(t.Context(), "DROP TABLE books"); err != nil {
		t.Fatal(err)
	}

	if _, err := books.Paginate(t.Context(), first, nil); err == nil {
		t.Error("Paginate counted a table that does not exist")
	}

	if _, err := books.Insert(t.Context(), data.Row{"title": "Dune"}); err == nil {
		t.Error("Insert wrote into a table that does not exist")
	}

	if _, err := books.Find(t.Context(), 1); err == nil {
		t.Error("Find read a table that does not exist")
	}
}

func TestOnMySQLTheIDIsTheLastInsertID(t *testing.T) {
	// SQLite answers the last insert id too: it stands in for MySQL, whose placeholders are the same.
	db := sqlite(t)
	books := data.NewSQLStorage(db, "mysql").Table("books")

	row, err := books.Insert(t.Context(), data.Row{"title": "Dune"})
	if err != nil || row["id"] != 1 {
		t.Errorf("Insert = %v, %v, want id 1", row, err)
	}

	if _, err := db.ExecContext(t.Context(), "DROP TABLE books"); err != nil {
		t.Fatal(err)
	}

	if _, err := books.Insert(t.Context(), data.Row{"title": "Emma"}); err == nil {
		t.Error("Insert wrote into a table that does not exist")
	}
}

func TestASQLTableFiltersAndCounts(t *testing.T) {
	books := data.NewSQLStorage(sqlite(t), "sqlite").Table("books")

	for _, title := range []string{"Dune", "Emma"} {
		if _, err := books.Insert(t.Context(), data.Row{"title": title}); err != nil {
			t.Fatal(err)
		}
	}

	all, err := books.Paginate(t.Context(), first, nil)
	if err != nil || all.Total != 2 || len(all.Items) != 2 {
		t.Errorf("Paginate = %v, %v, want 2 books", all, err)
	}

	emma, err := books.Paginate(t.Context(), first, map[string]any{"title": "Emma"})
	if err != nil || emma.Total != 1 || emma.Items[0]["title"] != "Emma" {
		t.Errorf("Paginate(title Emma) = %v, %v", emma, err)
	}
}

func TestASQLTableFindsNothingForAnUnknownID(t *testing.T) {
	if row, err := data.NewSQLStorage(sqlite(t), "sqlite").Table("books").Find(t.Context(), 9); row != nil || err != nil {
		t.Errorf("Find(9) = %v, %v, want nothing", row, err)
	}
}

func TestTheSQLStorageRejectsAnUnknownColumn(t *testing.T) {
	table := data.NewSQLStorage(sqlite(t), "sqlite").Table("books")

	if _, err := table.Insert(t.Context(), data.Row{"bad name": 1}); err == nil {
		t.Error("an invalid column was inserted")
	}

	if _, err := table.Paginate(t.Context(), data.Page{Number: 1, Size: 1}, map[string]any{"sort": "-1"}); err == nil {
		t.Error("an invalid column was sorted")
	}

	if _, err := table.Paginate(t.Context(), data.Page{Number: 1, Size: 1}, map[string]any{"bad name": 1}); err == nil {
		t.Error("an invalid column was filtered")
	}

	if _, err := table.Update(t.Context(), 1, data.Row{"missing": 1}); err == nil {
		t.Error("a missing column was updated")
	}

	if _, err := table.Update(t.Context(), 1, data.Row{"bad name": 1}); err == nil {
		t.Error("an invalid column was updated")
	}
}

func TestTheSQLStorageReportsATableItCannotRead(t *testing.T) {
	db := sqlite(t)
	storage := data.NewSQLStorage(db, "sqlite")

	// The rows of the view can be counted, but reading them overflows.
	view := "CREATE VIEW overflows AS SELECT 1 AS id, abs(-9223372036854775808) AS value"

	if _, err := db.ExecContext(t.Context(), view); err != nil {
		t.Fatal(err)
	}

	if _, err := storage.Table("overflows").Paginate(t.Context(), first, nil); err == nil {
		t.Error("rows that cannot be read were listed")
	}
}

func TestTheSQLStorageReportsADeleteFromAMissingTable(t *testing.T) {
	storage := data.NewSQLStorage(sqlite(t), "sqlite")

	if _, err := storage.Table("posts").Delete(t.Context(), 1); err == nil {
		t.Error("a missing table was deleted from")
	}
}
