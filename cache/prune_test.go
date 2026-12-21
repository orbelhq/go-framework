package cache_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/cache"
)

func TestPruneRemovesOnlyTheExpiredAndDamagedEntries(t *testing.T) {
	dir := t.TempDir()
	store := cache.New(dir)

	for key, ttl := range map[string]time.Duration{"forever": 0, "later": time.Hour, "gone": time.Nanosecond} {
		if err := store.Set(t.Context(), key, key, ttl); err != nil {
			t.Fatal(err)
		}
	}

	writeFile(t, dir, entryFile("damaged"), "{garbage")
	writeFile(t, dir, "openapi.json", "{garbage")

	time.Sleep(time.Millisecond)

	if err := store.Prune(t.Context()); err != nil {
		t.Fatal(err)
	}

	if left, _ := os.ReadDir(dir); len(left) != 3 {
		t.Errorf("Prune left %d files, want forever, later and openapi.json", len(left))
	}

	var value string

	for _, key := range []string{"forever", "later"} {
		if found, err := store.Get(t.Context(), key, &value); !found || err != nil {
			t.Errorf("Get(%s) after Prune = %v, %v", key, found, err)
		}
	}
}

func TestPruneOfACacheNeverWrittenDoesNothing(t *testing.T) {
	if err := cache.New(filepath.Join(t.TempDir(), "none")).Prune(t.Context()); err != nil {
		t.Errorf("Prune = %v, want nil", err)
	}
}

func TestPruneStopsWhenTheContextEnds(t *testing.T) {
	dir := t.TempDir()
	store := cache.New(dir)

	if err := store.Set(t.Context(), "gone", 1, time.Nanosecond); err != nil {
		t.Fatal(err)
	}

	time.Sleep(time.Millisecond)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := store.Prune(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Prune = %v, want context.Canceled", err)
	}

	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("Prune removed an entry after the end of its context")
	}
}

func TestPruneKeepsAnEntryItCannotRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, entryFile("folder")), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := cache.New(dir).Prune(t.Context()); err != nil {
		t.Errorf("Prune = %v, want nil", err)
	}

	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Error("Prune removed an entry it could not read")
	}
}
