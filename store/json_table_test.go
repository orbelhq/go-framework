package store_test

import (
	"context"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/store"
)

func TestAJSONTableReportsAFileItCannotUse(t *testing.T) {
	dir := t.TempDir()
	mkdir(t, filepath.Join(dir, "books.json"))

	books := store.NewStorage(dir).Table("books")
	errs := []error{
		errOf(books.Paginate(t.Context(), first, store.Query(nil, ""))),
		errOf(books.Insert(t.Context(), store.Row{"title": "Dune"})),
	}

	if slices.Contains(errs, nil) {
		t.Errorf("Paginate and Insert of a table that is a folder = %v, want each refused", errs)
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
	contents := map[string]string{
		"not JSON": "nope", "a key that is not an id": `{"note": null}`, "text after the table": `{} {}`,
	}

	read := slices.DeleteFunc(slices.Sorted(maps.Keys(contents)), func(name string) bool {
		return strings.Contains(findError(t, contents[name]), "is not a JSON table")
	})

	if len(read) > 0 {
		t.Errorf("Find read %q, want a file that is not a JSON table", read)
	}
}

// findError is the error of Find in a table books.json of that content, as text.
func findError(t *testing.T, content string) string {
	t.Helper()

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "books.json"), content)

	return fmt.Sprint(errOf(store.NewStorage(dir).Table("books").Find(t.Context(), 1)))
}

func TestAJSONTableSortsByTheFieldThenTheID(t *testing.T) {
	table := store.NewStorage(t.TempDir()).Table("books")
	insert(t, table, store.Row{"title": "b", "rank": 5}, store.Row{"title": "a", "rank": "x"}, store.Row{"title": "a"})

	want := map[string][]int{"title": {2, 3, 1}, "-title": {1, 3, 2}, "rank": {3, 1, 2}}
	got := map[string][]int{}

	for sort := range want {
		got[sort] = sortedIDs(t, table, sort)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("ids by sort = %v, want %v", got, want)
	}
}

// sortedIDs are the ids of the first page of the table, by the sort.
func sortedIDs(t *testing.T, table store.RowTable, sort string) []int {
	t.Helper()

	page, err := table.Paginate(t.Context(), first, store.Query(nil, sort))
	if err != nil {
		t.Error(err)
	}

	ids := make([]int, len(page.Entries))

	for i, row := range page.Entries {
		ids[i], _ = row["id"].(int)
	}

	return ids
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
