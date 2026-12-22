package cache

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
)

// rootOf opens the folder until the end of the test.
func rootOf(t *testing.T, dir string) *os.Root {
	t.Helper()

	folder, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = folder.Close() })

	return folder
}

// cancelOnRemove selects every entry and ends the context at the first one.
func cancelOnRemove(cancel context.CancelFunc) func(*os.Root, string) bool {
	return func(*os.Root, string) bool {
		cancel()

		return true
	}
}

func TestRemovingEntriesStopsWhenTheContextEnds(t *testing.T) {
	dir := t.TempDir()
	if err := errors.Join(New(dir).Set(t.Context(), "a", 1, 0), New(dir).Set(t.Context(), "b", 2, 0)); err != nil {
		t.Fatal(err)
	}

	// The first entry removed ends the context: the second stays.
	ctx, cancel := context.WithCancel(t.Context())
	err := removeEntries(ctx, rootOf(t, dir), cancelOnRemove(cancel))
	left, _ := os.ReadDir(dir)

	if got := []any{errors.Is(err, context.Canceled), len(left)}; !reflect.DeepEqual(got, []any{true, 1}) {
		t.Errorf("removeEntries canceled, entries left = %v, want true and 1", got)
	}
}

func TestRemovingEntriesReportsAFolderItCannotList(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root lists any folder")
	}

	if err := removeEntries(t.Context(), writeOnlyFolder(t), every); err == nil {
		t.Error("removeEntries listed a folder it cannot read")
	}
}

// writeOnlyFolder is a folder opened, then made write-only: it cannot be listed since.
func writeOnlyFolder(t *testing.T) *os.Root {
	t.Helper()

	dir := t.TempDir()
	folder := rootOf(t, dir)

	if err := os.Chmod(dir, 0o200); err != nil {
		t.Fatal(err)
	}

	return folder
}
