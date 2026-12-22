package orbel

import (
	"slices"
	"testing"
	"time"
)

func TestAMemoryCounterCountsEachKeyInItsWindow(t *testing.T) {
	counter := &memoryCounter{}
	got := []int{hits(t, counter, "ada"), hits(t, counter, "ada"), hits(t, counter, "ada"), hits(t, counter, "grace")}

	if !slices.Equal(got, []int{1, 2, 3, 1}) {
		t.Errorf("counts = %v, want 1, 2, 3 for one key, then 1 for another", got)
	}
}

// hits is the count of the key after one more hit in a window of an hour.
func hits(t *testing.T, counter *memoryCounter, key string) int {
	t.Helper()

	count, err := counter.Hit(t.Context(), key, time.Hour)
	if err != nil {
		t.Error(err)
	}

	return count
}

func TestAMemoryCounterForgetsTheWindowsThatEnded(t *testing.T) {
	counter := &memoryCounter{}
	_, _ = counter.Hit(t.Context(), "ada", time.Hour)
	counter.current--

	if count, _ := counter.Hit(t.Context(), "grace", time.Hour); count != 1 || len(counter.clients) != 1 {
		t.Errorf("count = %d, counts = %v, want only the new window", count, counter.clients)
	}
}
