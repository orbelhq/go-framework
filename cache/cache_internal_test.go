package cache

import (
	"context"
	"errors"
	"os"
	"testing"
)

func TestRemovingEntriesStopsWhenTheContextEnds(t *testing.T) {
	dir := t.TempDir()
	store := New(dir)

	if err := errors.Join(store.Set(t.Context(), "a", 1, 0), store.Set(t.Context(), "b", 2, 0)); err != nil {
		t.Fatal(err)
	}

	folder, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = folder.Close() })

	ctx, cancel := context.WithCancel(t.Context())

	// The first entry removed ends the context: the second stays.
	err = removeEntries(ctx, folder, func(*os.Root, string) bool {
		cancel()

		return true
	})

	if !errors.Is(err, context.Canceled) {
		t.Errorf("removeEntries = %v, want context.Canceled", err)
	}

	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("removeEntries left %d entries, want 1", len(left))
	}
}

func TestRemovingEntriesReportsAFolderItCannotList(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root lists any folder")
	}

	dir := t.TempDir()

	folder, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = folder.Close() })

	// Once write-only, the folder open since cannot be listed.
	if err := os.Chmod(dir, 0o200); err != nil {
		t.Fatal(err)
	}

	if err := removeEntries(t.Context(), folder, every); err == nil {
		t.Error("removeEntries listed a folder it cannot read")
	}
}
