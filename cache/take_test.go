package cache_test

import (
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/orbelhq/go-framework/cache"
)

// round is a value stored, then taken by several calls at once: how many got it, and their errors.
type round struct {
	winners int
	err     error
}

func TestAValueIsTakenOnceByCallsMadeAtOnce(t *testing.T) {
	store := cache.New(t.TempDir())
	rounds := make([]round, 50)

	// Many times, since the calls may follow each other by luck.
	for i := range rounds {
		rounds[i] = takenAtOnce(t, store)
	}

	if want := slices.Repeat([]round{{winners: 1}}, len(rounds)); !reflect.DeepEqual(rounds, want) {
		t.Errorf("winners and errors of each round = %v, want 1 and no error", rounds)
	}
}

// takenAtOnce stores the value of user:1, then takes it by twelve calls at once.
func takenAtOnce(t *testing.T, store *cache.Cache) round {
	t.Helper()

	var calls sync.WaitGroup

	taken, errs := make([]bool, 12), make([]error, 12)
	stored := store.Set(t.Context(), "user:1", "Ada", 0)

	for i := range taken {
		calls.Go(func() { taken[i], errs[i] = store.Take(t.Context(), "user:1") })
	}

	calls.Wait()

	return round{winners: len(slices.DeleteFunc(taken, isLost)), err: errors.Join(append(errs, stored)...)}
}

// isLost tells whether a call did not get the value.
func isLost(taken bool) bool {
	return !taken
}
