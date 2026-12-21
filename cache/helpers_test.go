package cache_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/cache"
)

// entryFile is the file of the entry of key.
func entryFile(key string) string {
	sum := sha256.Sum256([]byte(key))

	return hex.EncodeToString(sum[:]) + ".json"
}

// writeFile writes a file in the folder of the cache.
func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// newCache is a cache in a new folder, and that folder.
func newCache(t *testing.T) (*cache.Cache, string) {
	t.Helper()

	dir := t.TempDir()

	return cache.New(dir), dir
}

// set stores the value; an error fails the test.
func set(t *testing.T, store *cache.Cache, key string, value any, ttl time.Duration) {
	t.Helper()

	if err := store.Set(t.Context(), key, value, ttl); err != nil {
		t.Fatal(err)
	}
}

// read is what Get finds for the key: the value, whether it is found and the error.
func read[T any](ctx context.Context, store *cache.Cache, key string) []any {
	var value T

	found, err := store.Get(ctx, key, &value)

	return []any{value, found, err}
}

// fileNames are the names of the files of the folder.
func fileNames(t *testing.T, dir string) []string {
	t.Helper()

	entries, _ := os.ReadDir(dir)
	names := make([]string, len(entries))

	for i, entry := range entries {
		names[i] = entry.Name()
	}

	return names
}

// expire waits until an entry stored for a nanosecond has expired.
func expire() {
	time.Sleep(time.Millisecond)
}
