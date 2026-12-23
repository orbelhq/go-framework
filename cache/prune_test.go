package cache_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/v3/cache"
)

// pruneCase is a cache with an entry kept forever, one for an hour, one expired, one damaged, and a file that is not
// an entry, and its folder.
func pruneCase(t *testing.T) (*cache.Cache, string) {
	t.Helper()

	store, dir := newCache(t)
	must(t, store.Set(t.Context(), "forever", "forever", 0))
	must(t, store.Set(t.Context(), "later", "later", time.Hour))
	must(t, store.Set(t.Context(), "gone", "gone", time.Nanosecond))
	must(t, os.WriteFile(filepath.Join(dir, entryFile("damaged")), []byte("{garbage"), 0o600))
	must(t, os.WriteFile(filepath.Join(dir, "openapi.json"), []byte("{garbage"), 0o600))

	return store, dir
}

func TestPruneRemovesOnlyTheExpiredAndDamagedEntries(t *testing.T) {
	store, dir := pruneCase(t)
	expire()

	got := []any{store.Prune(t.Context()), len(fileNames(t, dir)),
		read[string](t.Context(), store, "forever"), read[string](t.Context(), store, "later")}

	if want := []any{nil, 3, []any{"forever", true, nil}, []any{"later", true, nil}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Prune, files left, forever, later = %v, want %v", got, want)
	}
}

func TestPruneOfACacheNeverWrittenDoesNothing(t *testing.T) {
	if err := cache.New(filepath.Join(t.TempDir(), "none")).Prune(t.Context()); err != nil {
		t.Errorf("Prune = %v, want nil", err)
	}
}

func TestPruneStopsWhenTheContextEnds(t *testing.T) {
	store, dir := newCache(t)
	must(t, store.Set(t.Context(), "gone", 1, time.Nanosecond))
	expire()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if got := []any{isCanceled(store.Prune(ctx)), len(fileNames(t, dir))}; !reflect.DeepEqual(got, []any{true, 1}) {
		t.Errorf("Prune canceled, files left = %v, want the entry kept", got)
	}
}

func TestPruneKeepsAnEntryItCannotRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, entryFile("folder")), 0o700); err != nil {
		t.Fatal(err)
	}

	if got := []any{cache.New(dir).Prune(t.Context()), len(fileNames(t, dir))}; !reflect.DeepEqual(got, []any{nil, 1}) {
		t.Errorf("Prune, files left = %v, want the entry it could not read kept", got)
	}
}
