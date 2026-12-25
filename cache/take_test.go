package cache_test

import (
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/orbelhq/go-framework/v3/cache"
)

func TestAValueIsTakenOnceByCallsMadeAtOnce(t *testing.T) {
	store := cache.New(t.TempDir())
	want := append(make([]bool, 11), true)

	// Many times, since the calls may follow each other by luck.
	for range 50 {
		must(t, store.Set(t.Context(), "user:1", "Ada", 0))

		if taken, err := takenAtOnce(t, store); !reflect.DeepEqual(taken, want) || err != nil {
			t.Fatalf("Take by 12 calls at once = %v, %v, want one true", taken, err)
		}
	}
}

// takenAtOnce is what twelve calls at once to Take the value of user:1 give, false first.
func takenAtOnce(t *testing.T, store *cache.Cache) ([]bool, error) {
	t.Helper()

	var calls sync.WaitGroup

	taken, errs := make([]bool, 12), make([]error, 12)

	for i := range taken {
		calls.Go(func() { taken[i], errs[i] = store.Take(t.Context(), "user:1") })
	}

	calls.Wait()
	slices.SortFunc(taken, falseFirst)

	return taken, errors.Join(errs...)
}

// falseFirst orders false before true.
func falseFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	default:
		return 1
	}
}
