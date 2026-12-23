package cache_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/v2/cache"
)

// missing is what read gives for a key that is not stored.
func missing[T any]() []any {
	var zero T

	return []any{zero, false, nil}
}

func TestAValueIsStoredReadAndDeleted(t *testing.T) {
	store := cache.New(t.TempDir() + "/cache")
	empty := read[string](t.Context(), store, "user:1")
	must(t, store.Set(t.Context(), "user:1", "Ada", 0))
	stored := read[string](t.Context(), store, "user:1")
	deleted, gone := store.Delete(t.Context(), "user:1"), read[string](t.Context(), store, "user:1")

	got, want := []any{empty, stored, deleted, gone, store.Delete(t.Context(), "user:1")},
		[]any{missing[string](), []any{"Ada", true, nil}, nil, missing[string](), nil}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("empty, stored, deleted, gone, deleted again = %v, want %v", got, want)
	}
}

func TestAValueIsTakenOnce(t *testing.T) {
	store := cache.New(t.TempDir() + "/cache")
	beforeAnyValue, folderErr := store.Take(t.Context(), "user:1")
	must(t, store.Set(t.Context(), "user:1", "Ada", 0))
	first, firstErr := store.Take(t.Context(), "user:1")
	second, secondErr := store.Take(t.Context(), "user:1")
	got := []any{beforeAnyValue, folderErr, first, firstErr, second, secondErr}

	if want := []any{false, nil, true, nil, false, nil}; !reflect.DeepEqual(got, want) {
		t.Errorf("Take without a folder, of a value, again = %v, want %v", got, want)
	}
}

func TestAnExpiredValueIsNotTaken(t *testing.T) {
	store := cache.New(t.TempDir())
	must(t, store.Set(t.Context(), "user:1", "Ada", time.Nanosecond))
	time.Sleep(time.Millisecond)

	if taken, err := store.Take(t.Context(), "user:1"); taken || err != nil {
		t.Errorf("Take of an expired value = %v, %v, want false, nil", taken, err)
	}
}

func TestAValueStoredUntilAPastDateHasExpired(t *testing.T) {
	store := cache.New(t.TempDir())
	must(t, store.Set(t.Context(), "user:1", "Ada", 0))
	must(t, store.Set(t.Context(), "user:1", "Grace", -time.Second))

	if got := read[string](t.Context(), store, "user:1"); !reflect.DeepEqual(got, missing[string]()) {
		t.Errorf("a value stored for -1s = %v, want it missing", got)
	}
}

func TestAnUnreadableValueIsNotTaken(t *testing.T) {
	dir := t.TempDir()
	hash := sha256.Sum256([]byte("user:1"))

	// A folder in place of the file of the key.
	folderErr := os.Mkdir(filepath.Join(dir, hex.EncodeToString(hash[:])+".json"), 0o700)
	taken, err := cache.New(dir).Take(t.Context(), "user:1")

	if got := []any{folderErr, taken, err != nil}; !reflect.DeepEqual(got, []any{nil, false, true}) {
		t.Errorf("Mkdir, Take, Take failed = %v, want nil, false, true", got)
	}
}

func TestAValueExpires(t *testing.T) {
	store := cache.New(t.TempDir())
	must(t, store.Set(t.Context(), "count", 3, time.Nanosecond))
	expire()

	if got := read[int](t.Context(), store, "count"); !reflect.DeepEqual(got, missing[int]()) {
		t.Errorf("Get of an expired key = %v", got)
	}
}

// counter computes 42 and counts its calls.
type counter struct {
	calls int
}

func (c *counter) compute(context.Context) (int, error) {
	c.calls++

	return 42, nil
}

func TestRememberComputesOnce(t *testing.T) {
	store, answer := cache.New(t.TempDir()), &counter{}
	first, firstErr := cache.Remember(t.Context(), store, cache.Entry{Key: "answer", TTL: time.Minute}, answer.compute)
	second, secondErr := cache.Remember(t.Context(), store, cache.Entry{Key: "answer", TTL: time.Minute}, answer.compute)

	got := []any{first, firstErr, second, secondErr, answer.calls}
	if want := []any{42, nil, 42, nil, 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("first, error, second, error, computations = %v, want %v", got, want)
	}
}

func TestRememberReturnsTheErrorOfTheComputation(t *testing.T) {
	failure := errors.New("down")
	failing := func(context.Context) (int, error) { return 0, failure }

	_, err := cache.Remember(t.Context(), cache.New(t.TempDir()), cache.Entry{Key: "other", TTL: time.Minute}, failing)
	if !errors.Is(err, failure) {
		t.Errorf("Remember error = %v, want %v", err, failure)
	}
}

func TestClearRemovesEveryKey(t *testing.T) {
	store, dir := newCache(t)
	must(t, store.Set(t.Context(), "a", "a", 0))
	must(t, store.Set(t.Context(), "b", "b", 0))
	must(t, os.WriteFile(filepath.Join(dir, "openapi.json"), []byte("{}"), 0o600))

	got := []any{store.Clear(t.Context()), fileNames(t, dir)}
	if !reflect.DeepEqual(got, []any{nil, []string{"openapi.json"}}) {
		t.Errorf("Clear = %v, want only openapi.json left", got)
	}
}

func TestAnUnreadableEntryIsAnError(t *testing.T) {
	store := cache.New(t.TempDir())
	function := store.Set(t.Context(), "bad", func() {}, 0)
	must(t, store.Set(t.Context(), "number", 1, 0))

	if asText := read[string](t.Context(), store, "number"); function == nil || asText[2] == nil {
		t.Errorf("Set of a function = %v, Get of a number into a string = %v, want both refused", function, asText)
	}
}

func TestADamagedEntryIsMissingUntilItIsReplaced(t *testing.T) {
	store, dir := newCache(t)
	must(t, os.WriteFile(filepath.Join(dir, entryFile("count")), []byte("{garbage"), 0o600))
	damaged := read[int](t.Context(), store, "count")
	must(t, store.Set(t.Context(), "count", 1, 0))

	got := []any{damaged, read[int](t.Context(), store, "count")}
	if want := []any{missing[int](), []any{1, true, nil}}; !reflect.DeepEqual(got, want) {
		t.Errorf("damaged, replaced = %v, want %v", got, want)
	}
}

func TestACanceledContextStopsTheCache(t *testing.T) {
	store := cache.New(t.TempDir())
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	errs := []error{
		store.Set(ctx, "key", 1, 0), store.Delete(ctx, "key"), store.Clear(ctx), store.Prune(ctx),
		getError(ctx, store, "key"),
	}
	if wrong := slices.DeleteFunc(errs, isCanceled); len(wrong) > 0 {
		t.Errorf("Set, Delete, Clear, Prune and Get answered %v, want context.Canceled", wrong)
	}
}

// getError is the error of Get.
func getError(ctx context.Context, store *cache.Cache, key string) error {
	_, err := store.Get(ctx, key, new(int))

	return err
}

// isCanceled tells whether the error comes from a canceled context.
func isCanceled(err error) bool {
	return errors.Is(err, context.Canceled)
}

func TestAValueThatJSONCannotEncodeIsNotStored(t *testing.T) {
	store := cache.New(t.TempDir())

	if err := store.Set(t.Context(), "ratio", math.Inf(1), time.Hour); err == nil {
		t.Error("Set stored +Inf")
	}
}

func TestGetStopsWhenTheFolderIsAFile(t *testing.T) {
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "cache"), []byte(""), 0o600))

	if got := read[string](t.Context(), cache.New(filepath.Join(dir, "cache")), "key"); got[1] == true || got[2] == nil {
		t.Errorf("Get = %v, want the error of the folder", got)
	}
}

func TestAnEntryThatIsAFolderIsAnError(t *testing.T) {
	store, dir := newCache(t)

	if err := os.MkdirAll(filepath.Join(dir, entryFile("folder"), "kept"), 0o700); err != nil {
		t.Fatal(err)
	}

	got := []any{getError(t.Context(), store, "folder") != nil, store.Clear(t.Context()) != nil}
	if !reflect.DeepEqual(got, []any{true, true}) {
		t.Errorf("Get and Clear of an entry that is a folder failed: %v, want both", got)
	}
}

func TestGetLeavesAnExpiredEntryToPrune(t *testing.T) {
	store, dir := newCache(t)
	must(t, store.Set(t.Context(), "count", 3, time.Nanosecond))
	expire()

	expired, kept := read[int](t.Context(), store, "count"), len(fileNames(t, dir))
	pruned, left := store.Prune(t.Context()), len(fileNames(t, dir))

	if got, want := []any{expired, kept, pruned, left}, []any{missing[int](), 1, nil, 0}; !reflect.DeepEqual(got, want) {
		t.Errorf("Get, files after Get, Prune, files after Prune = %v, want %v", got, want)
	}
}
