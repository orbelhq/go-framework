package orbel

import (
	"strconv"
	"testing"
	"time"
)

// fullCounter is a memory counter that already counts maxClients clients in its window, named 0, 1, 2...
func fullCounter(t *testing.T) *memoryCounter {
	t.Helper()

	counter := &memoryCounter{}

	for i := range maxClients {
		_, _ = counter.Hit(t.Context(), strconv.Itoa(i), time.Hour)
	}

	return counter
}

func TestTheNewClientsBeyondTheLimitOfAMemoryCounterShareOneCount(t *testing.T) {
	counter := fullCounter(t)
	first, _ := counter.Hit(t.Context(), "ada", time.Hour)
	second, _ := counter.Hit(t.Context(), "grace", time.Hour)
	known, _ := counter.Hit(t.Context(), "0", time.Hour)

	got := [4]int{first, second, known, len(counter.counts)}

	if want := [4]int{1, 2, 2, maxClients + 1}; got != want {
		t.Errorf("new, next new, known client and keys = %v, want %v", got, want)
	}
}
