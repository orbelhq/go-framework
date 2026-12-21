package data_test

import (
	"context"
	"database/sql"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/data"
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
	Sort  string  `json:"sort,omitempty"`
}

var first = data.Page{Number: 1, Size: 10}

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
	books := data.NewStore[Book](data.NewStorage(t.TempDir()))

	for _, title := range []string{"Dune", "Emma", "Ulysses"} {
		price := 9.5

		if title == "Ulysses" {
			price = 12
		}

		if _, err := books.Create(t.Context(), Book{Title: title, Price: price}); err != nil {
			t.Fatal(err)
		}
	}

	page, err := books.Paginate(t.Context(), first, bookFilter{Price: 9.5, Sort: "price"})

	if err != nil || len(page.Items) != 2 || page.Items[0].Title != "Dune" || page.Items[1].Title != "Emma" {
		t.Errorf("Paginate(price 9.5) = %+v, %v, want Dune then Emma", page.Items, err)
	}

	all, err := books.Paginate(t.Context(), first, nil)

	if err != nil || all.Total != 3 {
		t.Errorf("Paginate(nil) = %d books, %v, want 3", all.Total, err)
	}
}

func TestAStoreRefusesValuesThatAreNotAStruct(t *testing.T) {
	books := data.NewStore[Book](data.NewStorage(t.TempDir()))

	if _, err := books.Paginate(t.Context(), first, "title"); err == nil {
		t.Error("Paginate accepted a string as filter")
	}

	if _, err := books.Create(t.Context(), math.Inf(1)); err == nil {
		t.Error("Create accepted +Inf as values")
	}
}

func TestAStoreReportsARowThatDoesNotFitItsModel(t *testing.T) {
	storage := data.NewStorage(t.TempDir())

	if _, err := storage.Table("books").Insert(t.Context(), data.Row{"title": 7}); err != nil {
		t.Fatal(err)
	}

	books := data.NewStore[Book](storage)

	if _, err := books.Paginate(t.Context(), first, nil); err == nil {
		t.Error("Paginate hydrated a number into a string")
	}

	if _, err := books.Create(t.Context(), data.Row{"title": 8}); err == nil {
		t.Error("Create hydrated a number into a string")
	}
}

func TestAStoreReportsTheErrorOfItsTable(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "empty.db"))

	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	books := data.NewStore[Book](data.NewSQLStorage(db, "sqlite"))

	if _, err := books.Paginate(t.Context(), first, nil); err == nil {
		t.Error("Paginate read a table that does not exist")
	}
}

func TestAJSONTableReportsAFileItCannotUse(t *testing.T) {
	dir := t.TempDir()

	if err := os.Mkdir(filepath.Join(dir, "books.json"), 0o750); err != nil {
		t.Fatal(err)
	}

	books := data.NewStorage(dir).Table("books")

	if _, err := books.Paginate(t.Context(), first, nil); err == nil {
		t.Error("Paginate read a folder")
	}

	if _, err := books.Insert(t.Context(), data.Row{"title": "Dune"}); err == nil {
		t.Error("Insert read a folder")
	}
}

func TestAJSONTableStopsOnACanceledRequestAndRefusesAnInfinity(t *testing.T) {
	books := data.NewStorage(t.TempDir()).Table("books")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := books.Find(ctx, 1); err == nil {
		t.Error("Find read after the request was canceled")
	}

	if _, err := books.Insert(t.Context(), data.Row{"price": math.Inf(1)}); err == nil {
		t.Error("Insert stored +Inf")
	}
}

func TestATableNameMustBeSnakeCase(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Table accepted the name Books")
		}
	}()

	data.NewStorage(t.TempDir()).Table("Books")
}

func TestUniqueReportsTheErrorOfItsTable(t *testing.T) {
	dir := t.TempDir()

	if err := os.Mkdir(filepath.Join(dir, "books.json"), 0o750); err != nil {
		t.Fatal(err)
	}

	if _, err := data.NewStorage(dir).Unique(t.Context(), "books", "title", "Dune", 0); err == nil {
		t.Error("Unique read a folder")
	}
}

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

func TestAJSONTableReportsAFileThatIsNotJSON(t *testing.T) {
	dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, "books.json"), []byte("nope"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := data.NewStorage(dir).Table("books").Find(t.Context(), 1); err == nil {
		t.Error("Find read a file that is not JSON")
	}
}

func TestAJSONTableSortsByTheFieldThenTheID(t *testing.T) {
	table := data.NewStorage(t.TempDir()).Table("books")

	for _, row := range []data.Row{{"title": "b", "rank": 5}, {"title": "a", "rank": "x"}, {"title": "a"}} {
		if _, err := table.Insert(t.Context(), row); err != nil {
			t.Fatal(err)
		}
	}

	for sort, want := range map[string][]int{"title": {2, 3, 1}, "-title": {1, 3, 2}, "rank": {3, 1, 2}} {
		page, err := table.Paginate(t.Context(), first, map[string]any{"sort": sort})
		ids := []int{}

		for _, row := range page.Items {
			id, _ := row["id"].(int)
			ids = append(ids, id)
		}

		if err != nil || !slices.Equal(ids, want) {
			t.Errorf("sort %s = %v, %v, want %v", sort, ids, err, want)
		}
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

func TestExistsFindsTheRowOfAnID(t *testing.T) {
	storage := data.NewStorage(t.TempDir())

	if _, err := storage.Table("books").Insert(t.Context(), data.Row{"title": "Dune"}); err != nil {
		t.Fatal(err)
	}

	for id, want := range map[int]bool{1: true, 2: false} {
		if found, err := storage.Exists(t.Context(), "books", id); err != nil || found != want {
			t.Errorf("Exists(books, %d) = %v, %v, want %v", id, found, err, want)
		}
	}
}

func TestRowsWithoutTheSortedFieldComeFirst(t *testing.T) {
	table := data.NewStorage(t.TempDir()).Table("users")
	_, _ = table.Insert(t.Context(), data.Row{"name": "Zoe"})
	_, _ = table.Insert(t.Context(), data.Row{})
	page, _ := table.Paginate(t.Context(), data.Page{Number: 1, Size: 10}, map[string]any{"sort": "name"})

	if len(page.Items) != 2 || page.Items[0]["name"] != nil {
		t.Errorf("items = %v", page.Items)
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

	if _, err := data.NewSQLStorage(sqlite(t), "sqlite").Table("posts").Delete(t.Context(), 1); err == nil {
		t.Error("a missing table was deleted from")
	}
}
