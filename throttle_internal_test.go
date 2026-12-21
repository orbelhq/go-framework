package orbel

import (
	"testing"
	"time"
)

func TestAMemoryCounterCountsEachKeyInItsWindow(t *testing.T) {
	counter := &memoryCounter{}

	for want, key := range []string{"ada", "ada", "ada"} {
		if count, err := counter.Hit(t.Context(), key, time.Hour); err != nil || count != want+1 {
			t.Errorf("hit %d = %d, %v", want+1, count, err)
		}
	}

	if count, _ := counter.Hit(t.Context(), "grace", time.Hour); count != 1 {
		t.Errorf("another key = %d, want 1", count)
	}
}

func TestAMemoryCounterForgetsTheWindowsThatEnded(t *testing.T) {
	counter := &memoryCounter{}
	_, _ = counter.Hit(t.Context(), "ada", time.Hour)
	counter.current--

	if count, _ := counter.Hit(t.Context(), "grace", time.Hour); count != 1 || len(counter.counts) != 1 {
		t.Errorf("count = %d, counts = %v, want only the new window", count, counter.counts)
	}
}
