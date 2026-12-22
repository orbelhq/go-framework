package store_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/store"
)

// fullBooks is a table whose file has more than 8 MiB, with its folder.
func fullBooks(t *testing.T) (store.RowTable, string) {
	t.Helper()

	dir := t.TempDir()
	long := strings.Repeat("a", 8<<20)
	writeFile(t, filepath.Join(dir, "books.json"), `{"1": {"title": "`+long+`"}, "2": {"title": "Dune"}}`)

	return store.NewStorage(dir).Table("books"), dir
}

func TestAFullJSONTableRefusesAnInsertAndAnUpdate(t *testing.T) {
	books, _ := fullBooks(t)

	_, inserted := books.Insert(t.Context(), store.Row{"title": "Emma"})
	_, updated := books.Update(t.Context(), 2, store.Row{"title": "Emma"})

	if !errors.Is(inserted, store.ErrFull) || !errors.Is(updated, store.ErrFull) {
		t.Errorf("Insert and Update = %v and %v, want ErrFull twice", inserted, updated)
	}
}

func TestAWriteThatAFullJSONTableRefusesLeavesItsFile(t *testing.T) {
	books, dir := fullBooks(t)
	before, _ := fs.ReadFile(os.DirFS(dir), "books.json")
	_, _ = books.Insert(t.Context(), store.Row{"title": "Emma"})

	if after, _ := fs.ReadFile(os.DirFS(dir), "books.json"); !bytes.Equal(before, after) {
		t.Error("a refused write changed the file")
	}
}

func TestADeleteMakesRoomInAFullJSONTable(t *testing.T) {
	books, _ := fullBooks(t)

	_, small := books.Delete(t.Context(), 2)
	_, large := books.Delete(t.Context(), 1)
	_, inserted := books.Insert(t.Context(), store.Row{"title": "Emma"})

	if err := errors.Join(small, large, inserted); err != nil {
		t.Errorf("two deletes then an insert = %v, want none refused", err)
	}
}

func TestAJSONTableTakesExactly8MiB(t *testing.T) {
	if err := growTo(t, 8<<20); err != nil {
		t.Errorf("a file of 8 MiB = %v, want it stored", err)
	}

	if err := growTo(t, 8<<20+1); !errors.Is(err, store.ErrFull) {
		t.Errorf("a file of 8 MiB and one byte = %v, want ErrFull", err)
	}
}

// growTo updates the row of a new table so that its file has this size.
func growTo(t *testing.T, size int) error {
	t.Helper()

	dir := t.TempDir()
	books := store.NewStorage(dir).Table("books")
	_, inserted := books.Insert(t.Context(), store.Row{"title": ""})
	content, _ := fs.ReadFile(os.DirFS(dir), "books.json")
	_, updated := books.Update(t.Context(), 1, store.Row{"title": strings.Repeat("a", size-len(content))})

	return errors.Join(inserted, updated)
}
