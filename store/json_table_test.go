package store_test

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/store"
)

func TestAJSONTableReportsAFileItCannotUse(t *testing.T) {
	dir := t.TempDir()

	if err := os.Mkdir(filepath.Join(dir, "books.json"), 0o750); err != nil {
		t.Fatal(err)
	}

	books := store.NewStorage(dir).Table("books")

	if _, err := books.Paginate(t.Context(), first, store.Query(nil, "")); err == nil {
		t.Error("Paginate read a folder")
	}

	if _, err := books.Insert(t.Context(), store.Row{"title": "Dune"}); err == nil {
		t.Error("Insert read a folder")
	}
}

func TestAJSONTableStopsOnACanceledRequestAndRefusesAnInfinity(t *testing.T) {
	books := store.NewStorage(t.TempDir()).Table("books")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := books.Find(ctx, 1); err == nil {
		t.Error("Find read after the request was canceled")
	}

	if _, err := books.Insert(t.Context(), store.Row{"price": math.Inf(1)}); err == nil {
		t.Error("Insert stored +Inf")
	}
}

func TestAJSONTableReportsAFolderThatIsAFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "data")

	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := store.NewStorage(file).Table("books").Find(t.Context(), 1); err == nil {
		t.Error("Find read a table under a file")
	}
}

func TestAJSONTableReportsAFileThatIsNotATable(t *testing.T) {
	for name, content := range map[string]string{"not JSON": "nope", "a key that is not an id": `{"note": null}`} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()

			if err := os.WriteFile(filepath.Join(dir, "books.json"), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}

			_, err := store.NewStorage(dir).Table("books").Find(t.Context(), 1)
			if err == nil || !strings.Contains(err.Error(), "is not a JSON table") {
				t.Errorf("Find = %v, want a file that is not a JSON table", err)
			}
		})
	}
}

func TestAJSONTableSortsByTheFieldThenTheID(t *testing.T) {
	table := store.NewStorage(t.TempDir()).Table("books")

	for _, row := range []store.Row{{"title": "b", "rank": 5}, {"title": "a", "rank": "x"}, {"title": "a"}} {
		if _, err := table.Insert(t.Context(), row); err != nil {
			t.Fatal(err)
		}
	}

	for sort, want := range map[string][]int{"title": {2, 3, 1}, "-title": {1, 3, 2}, "rank": {3, 1, 2}} {
		page, err := table.Paginate(t.Context(), first, store.Query(nil, sort))
		ids := []int{}

		for _, row := range page.Entries {
			id, _ := row["id"].(int)
			ids = append(ids, id)
		}

		if err != nil || !slices.Equal(ids, want) {
			t.Errorf("sort %s = %v, %v, want %v", sort, ids, err, want)
		}
	}
}

func TestRowsWithoutTheSortedFieldComeFirst(t *testing.T) {
	table := store.NewStorage(t.TempDir()).Table("users")
	_, _ = table.Insert(t.Context(), store.Row{"name": "Zoe"})
	_, _ = table.Insert(t.Context(), store.Row{})
	page, _ := table.Paginate(t.Context(), store.PageRequest{Number: 1, Size: 10}, store.Query(nil, "name"))

	if len(page.Entries) != 2 || page.Entries[0]["name"] != nil {
		t.Errorf("items = %v", page.Entries)
	}
}
