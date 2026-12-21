package cache_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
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

func TestAValueIsStoredReadAndDeleted(t *testing.T) {
	store := cache.New(t.TempDir() + "/cache")

	var name string

	if found, err := store.Get(t.Context(), "user:1", &name); found || err != nil {
		t.Fatalf("Get on an empty cache = %v, %v", found, err)
	}

	if err := store.Set(t.Context(), "user:1", "Ada", 0); err != nil {
		t.Fatal(err)
	}

	if found, err := store.Get(t.Context(), "user:1", &name); !found || err != nil || name != "Ada" {
		t.Errorf("Get = %v, %v, %q, want Ada", found, err, name)
	}

	if err := store.Delete(t.Context(), "user:1"); err != nil {
		t.Fatal(err)
	}

	if found, _ := store.Get(t.Context(), "user:1", &name); found {
		t.Error("the key is still there after Delete")
	}

	if err := store.Delete(t.Context(), "user:1"); err != nil {
		t.Errorf("Delete of a missing key = %v", err)
	}
}

func TestAValueExpires(t *testing.T) {
	store := cache.New(t.TempDir())

	var count int

	if err := store.Set(t.Context(), "count", 3, time.Nanosecond); err != nil {
		t.Fatal(err)
	}

	time.Sleep(time.Millisecond)

	if found, err := store.Get(t.Context(), "count", &count); found || err != nil {
		t.Errorf("Get of an expired key = %v, %v", found, err)
	}
}

func TestRememberComputesOnce(t *testing.T) {
	store := cache.New(t.TempDir())
	calls := 0
	compute := func(context.Context) (int, error) {
		calls++

		return 42, nil
	}

	for range 2 {
		if value, err := cache.Remember(t.Context(), store, "answer", time.Minute, compute); value != 42 || err != nil {
			t.Errorf("Remember = %d, %v", value, err)
		}
	}

	if calls != 1 {
		t.Errorf("compute ran %d times, want 1", calls)
	}

	failure := errors.New("down")

	failing := func(context.Context) (int, error) { return 0, failure }

	_, err := cache.Remember(t.Context(), store, "other", time.Minute, failing)
	if !errors.Is(err, failure) {
		t.Errorf("Remember error = %v, want %v", err, failure)
	}
}

func TestClearRemovesEveryKey(t *testing.T) {
	dir := t.TempDir()
	store := cache.New(dir)

	for _, key := range []string{"a", "b"} {
		if err := store.Set(t.Context(), key, key, 0); err != nil {
			t.Fatal(err)
		}
	}

	writeFile(t, dir, "openapi.json", "{}")

	if err := store.Clear(t.Context()); err != nil {
		t.Fatal(err)
	}

	if files, _ := os.ReadDir(dir); len(files) != 1 || files[0].Name() != "openapi.json" {
		t.Errorf("Clear left %v, want only openapi.json", files)
	}
}

func TestAnUnreadableEntryIsAnError(t *testing.T) {
	store := cache.New(t.TempDir())

	if err := store.Set(t.Context(), "bad", func() {}, 0); err == nil {
		t.Error("Set stored a function")
	}

	if err := store.Set(t.Context(), "number", 1, 0); err != nil {
		t.Fatal(err)
	}

	var text string

	if _, err := store.Get(t.Context(), "number", &text); err == nil {
		t.Error("Get read a number into a string")
	}
}

func TestADamagedEntryIsMissingUntilItIsReplaced(t *testing.T) {
	dir := t.TempDir()
	store := cache.New(dir)
	writeFile(t, dir, entryFile("count"), "{garbage")

	var count int

	if found, err := store.Get(t.Context(), "count", &count); found || err != nil {
		t.Fatalf("Get of a damaged entry = %v, %v, want missing", found, err)
	}

	if err := store.Set(t.Context(), "count", 1, 0); err != nil {
		t.Fatal(err)
	}

	if found, err := store.Get(t.Context(), "count", &count); !found || err != nil || count != 1 {
		t.Errorf("Get after Set = %v, %v, %d, want 1", found, err, count)
	}
}

func TestACanceledContextStopsTheCache(t *testing.T) {
	store := cache.New(t.TempDir())
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var value int

	for name, err := range map[string]error{
		"Set":    store.Set(ctx, "key", 1, 0),
		"Delete": store.Delete(ctx, "key"),
		"Clear":  store.Clear(ctx),
		"Prune":  store.Prune(ctx),
	} {
		if !errors.Is(err, context.Canceled) {
			t.Errorf("%s = %v, want context.Canceled", name, err)
		}
	}

	if _, err := store.Get(ctx, "key", &value); !errors.Is(err, context.Canceled) {
		t.Errorf("Get = %v, want context.Canceled", err)
	}
}

func TestAValueThatJSONCannotEncodeIsNotStored(t *testing.T) {
	store := cache.New(t.TempDir())

	if err := store.Set(t.Context(), "ratio", math.Inf(1), time.Hour); err == nil {
		t.Error("Set stored +Inf")
	}
}

func TestGetStopsWhenTheFolderIsAFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "cache")

	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	var value string

	if found, err := cache.New(file).Get(t.Context(), "key", &value); err == nil || found {
		t.Errorf("Get = %v, %v, want the error of the folder", found, err)
	}
}

func TestAnEntryThatIsAFolderIsAnError(t *testing.T) {
	dir := t.TempDir()

	if err := os.MkdirAll(filepath.Join(dir, entryFile("folder"), "kept"), 0o700); err != nil {
		t.Fatal(err)
	}

	store := cache.New(dir)

	var value string

	if found, err := store.Get(t.Context(), "folder", &value); err == nil || found {
		t.Errorf("Get = %v, %v, want the error of the folder", found, err)
	}

	if err := store.Clear(t.Context()); err == nil {
		t.Error("Clear removed a folder that is not empty")
	}
}

func TestGetLeavesAnExpiredEntryToPrune(t *testing.T) {
	dir := t.TempDir()
	store := cache.New(dir)

	if err := store.Set(t.Context(), "count", 3, time.Nanosecond); err != nil {
		t.Fatal(err)
	}

	time.Sleep(time.Millisecond)

	var count int

	if found, err := store.Get(t.Context(), "count", &count); found || err != nil {
		t.Fatalf("Get of an expired key = %v, %v", found, err)
	}

	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Errorf("Get removed the expired entry: %d files", len(files))
	}

	if err := store.Prune(t.Context()); err != nil {
		t.Fatal(err)
	}

	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Errorf("Prune left %d files", len(files))
	}
}
