package store_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/orbelhq/go-framework/store"
)

// errOf is the error of a call that also returns a value.
func errOf[T any](_ T, err error) error {
	return err
}

// openSQLite opens a new SQLite database, closed at the end of the test.
func openSQLite(t *testing.T, name string) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), name))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	return db
}

// execute runs the statement; an error fails the test.
func execute(t *testing.T, db *sql.DB, statement string) {
	t.Helper()

	if _, err := db.ExecContext(t.Context(), statement); err != nil {
		t.Fatal(err)
	}
}

// create stores a model of each value; an error fails the test.
func create[M, V any](t *testing.T, models *store.Table[M], values ...V) {
	t.Helper()

	for _, value := range values {
		createOne(t, models, value)
	}
}

// createOne stores a model of the value; an error fails the test.
func createOne[M, V any](t *testing.T, models *store.Table[M], value V) {
	t.Helper()

	if _, err := models.Create(t.Context(), value); err != nil {
		t.Fatal(err)
	}
}

// insert stores the rows; an error fails the test.
func insert(t *testing.T, table store.RowTable, rows ...store.Row) {
	t.Helper()

	for _, row := range rows {
		insertOne(t, table, row)
	}
}

// insertOne stores the row; an error fails the test.
func insertOne(t *testing.T, table store.RowTable, row store.Row) {
	t.Helper()

	if _, err := table.Insert(t.Context(), row); err != nil {
		t.Fatal(err)
	}
}

// titled are books of those titles.
func titled(titles ...string) []Book {
	books := make([]Book, len(titles))

	for i, title := range titles {
		books[i] = Book{Title: title}
	}

	return books
}

// titlesOf are the titles of the books.
func titlesOf(books []Book) []string {
	titles := make([]string, len(books))

	for i, book := range books {
		titles[i] = book.Title
	}

	return titles
}

// repeat is the next n values.
func repeat[T any](n int, next func() T) []T {
	values := make([]T, n)

	for i := range values {
		values[i] = next()
	}

	return values
}

// mkdir makes the folder; an error fails the test.
func mkdir(t *testing.T, dir string) {
	t.Helper()

	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
}

// writeFile writes the file; an error fails the test.
func writeFile(t *testing.T, file, content string) {
	t.Helper()

	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
