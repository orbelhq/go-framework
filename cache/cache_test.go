package cache_test

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/cache"
)

func TestAValueIsStoredReadAndDeleted(t *testing.T) {
	store := cache.New(t.TempDir() + "/cache")

	var name string

	if found, err := store.Get("user:1", &name); found || err != nil {
		t.Fatalf("Get on an empty cache = %v, %v", found, err)
	}

	if err := store.Set("user:1", "Ada", 0); err != nil {
		t.Fatal(err)
	}

	if found, err := store.Get("user:1", &name); !found || err != nil || name != "Ada" {
		t.Errorf("Get = %v, %v, %q, want Ada", found, err, name)
	}

	if err := store.Delete("user:1"); err != nil {
		t.Fatal(err)
	}

	if found, _ := store.Get("user:1", &name); found {
		t.Error("the key is still there after Delete")
	}

	if err := store.Delete("user:1"); err != nil {
		t.Errorf("Delete of a missing key = %v", err)
	}
}

func TestAValueExpires(t *testing.T) {
	store := cache.New(t.TempDir())

	var count int

	if err := store.Set("count", 3, time.Nanosecond); err != nil {
		t.Fatal(err)
	}

	time.Sleep(time.Millisecond)

	if found, err := store.Get("count", &count); found || err != nil {
		t.Errorf("Get of an expired key = %v, %v", found, err)
	}
}

func TestRememberComputesOnce(t *testing.T) {
	store := cache.New(t.TempDir())
	calls := 0
	compute := func() (int, error) {
		calls++

		return 42, nil
	}

	for range 2 {
		if value, err := cache.Remember(store, "answer", time.Minute, compute); value != 42 || err != nil {
			t.Errorf("Remember = %d, %v", value, err)
		}
	}

	if calls != 1 {
		t.Errorf("compute ran %d times, want 1", calls)
	}

	failure := errors.New("down")

	if _, err := cache.Remember(store, "other", time.Minute, func() (int, error) { return 0, failure }); err != failure {
		t.Errorf("Remember error = %v, want %v", err, failure)
	}
}

func TestClearRemovesEveryKey(t *testing.T) {
	dir := t.TempDir()
	store := cache.New(dir)

	for _, key := range []string{"a", "b"} {
		if err := store.Set(key, key, 0); err != nil {
			t.Fatal(err)
		}
	}

	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}

	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Errorf("%d files left after Clear", len(files))
	}
}

func TestAnUnreadableEntryIsAnError(t *testing.T) {
	store := cache.New(t.TempDir())

	if err := store.Set("bad", func() {}, 0); err == nil {
		t.Error("Set stored a function")
	}

	if err := store.Set("number", 1, 0); err != nil {
		t.Fatal(err)
	}

	var text string

	if _, err := store.Get("number", &text); err == nil {
		t.Error("Get read a number into a string")
	}
}
