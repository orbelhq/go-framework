package store_test

import (
	"reflect"
	"testing"

	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/store"
)

// Folder is a model whose parent may be null: a folder at the top has none.
type Folder struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	ParentID *int   `json:"parent_id"`
}

// newFolder is a folder to create, and folderFilter a filter on two fields, one of them always there.
type (
	newFolder struct {
		Name     string `json:"name"`
		ParentID *int   `json:"parent_id"`
	}
	folderFilter struct {
		ParentID *int   `json:"parent_id"`
		Name     string `json:"name,omitempty"`
	}
)

// folders are the same four folders in a JSON table and in a SQLite one: b and a at the top, then two c in b.
func folders(t *testing.T) map[string]*store.Table[Folder] {
	t.Helper()

	db := sqlite(t)
	execute(t, db, "CREATE TABLE folders (id INTEGER PRIMARY KEY, name TEXT NOT NULL, parent_id INTEGER)")

	tables := map[string]*store.Table[Folder]{
		"json":   store.NewTable[Folder](store.NewStorage(t.TempDir())),
		"sqlite": store.NewTable[Folder](store.NewSQLStorage(db, database.SQLite)),
	}

	for _, table := range tables {
		create(t, table, newFolder{Name: "b"}, newFolder{Name: "a"}, newFolder{"c", new(1)}, newFolder{"c", new(1)})
	}

	return tables
}

// foldersFound are the ids of the folders that the filter finds in the order of the sort, and their total.
func foldersFound(t *testing.T, table *store.Table[Folder], filter any, sort string) []int {
	t.Helper()

	page, err := table.Paginate(t.Context(), first, filter, store.SortBy(sort))
	if err != nil {
		t.Error(err)
	}

	found := []int{page.Total}

	for _, folder := range page.Entries {
		found = append(found, folder.ID)
	}

	return found
}

// onBoth reads the folders of each storage, and reports the storage whose reading is not the one wanted.
func onBoth(t *testing.T, want any, read func(table *store.Table[Folder]) any) {
	t.Helper()

	got := map[string]any{}

	for name, table := range folders(t) {
		got[name] = read(table)
	}

	if both := map[string]any{"json": want, "sqlite": want}; !reflect.DeepEqual(got, both) {
		t.Errorf("read on each storage = %v, want %v on both", got, want)
	}
}

func TestANilFilterFindsTheRowsWithoutAValueOnBothStorages(t *testing.T) {
	onBoth(t, [][]int{{2, 1, 2}, {1, 2}, {2, 3, 4}}, func(table *store.Table[Folder]) any {
		return [][]int{
			foldersFound(t, table, folderFilter{}, "id"),
			foldersFound(t, table, folderFilter{Name: "a"}, "id"),
			foldersFound(t, table, folderFilter{ParentID: new(1), Name: "c"}, "id"),
		}
	})
}

func TestTiesFollowTheirIDsInBothDirectionsOnBothStorages(t *testing.T) {
	onBoth(t, [][]int{{4, 2, 1, 3, 4}, {4, 3, 4, 1, 2}}, func(table *store.Table[Folder]) any {
		return [][]int{foldersFound(t, table, nil, "name"), foldersFound(t, table, nil, "-name")}
	})
}
