package orbel

import (
	"fmt"
	"net/netip"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/v2/database"
	"github.com/orbelhq/go-framework/v2/store"
)

// flooded is a memory counter that already counts maxClients clients of 10.0.0.0/8 in its window, from 10.0.0.0.
func flooded(t *testing.T) *memoryCounter {
	t.Helper()

	counter := &memoryCounter{prefix: "throttle.api."}

	for address, i := netip.MustParseAddr("10.0.0.0"), 0; i < maxClients; address, i = address.Next(), i+1 {
		_, _ = counter.Hit(t.Context(), "throttle.api."+address.String(), time.Hour)
	}

	return counter
}

// hitsOf are the counts of the clients, one hit after another.
func hitsOf(t *testing.T, counter *memoryCounter, clients ...string) []int {
	t.Helper()

	counts := make([]int, len(clients))

	for i, client := range clients {
		counts[i] = hits(t, counter, "throttle.api."+client)
	}

	return counts
}

func TestTheNewClientsBeyondTheLimitOfAMemoryCounterShareTheCountOfTheirNetwork(t *testing.T) {
	counter := flooded(t)
	version4 := hitsOf(t, counter, "10.0.0.0", "203.0.113.7", "203.0.200.1", "203.1.0.1")
	version6 := hitsOf(t, counter, "2001:db8:1:1::/64", "2001:db8:1:2::/64", "2001:db8:2:1::/64")

	if !slices.Equal(version4, []int{2, 1, 2, 1}) {
		t.Errorf("counts of a known client, then of two in a /16 and one in another = %v, want 2, 1, 2, 1", version4)
	}

	if !slices.Equal(version6, []int{1, 2, 1}) {
		t.Errorf("counts of two clients in a /48 and one in another = %v, want 1, 2, 1", version6)
	}
}

func TestTheNewNetworksBeyondTheLimitOfAMemoryCounterShareOneCount(t *testing.T) {
	counter := flooded(t)

	for i := range maxClients {
		_ = hits(t, counter, fmt.Sprintf("throttle.api.2001:%x:%x::/64", i>>16, i&0xffff))
	}

	got := hitsOf(t, counter, "203.0.113.7", "198.51.100.1")
	got = append(got, len(counter.clients), len(counter.networks))

	if want := []int{1, 2, maxClients, maxClients + 1}; !slices.Equal(got, want) {
		t.Errorf("counts of two clients, clients and networks = %v, want %v", got, want)
	}
}

// counterIn is a database counter with its table, in a new database.
func counterIn(t *testing.T) *DatabaseCounter {
	t.Helper()

	db, err := database.Open(t.Context(), "sqlite:"+filepath.Join(t.TempDir(), "counters.sqlite"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.ExecContext(t.Context(),
		"CREATE TABLE counters (id VARCHAR(64) PRIMARY KEY, hits BIGINT NOT NULL, expires_at BIGINT NOT NULL)"); err != nil {
		t.Fatal(err)
	}

	return &DatabaseCounter{storage: store.New(db), db: db}
}

func TestTheNewClientsOfAFloodShareTheRowsOfTheirNetworkInTheDatabase(t *testing.T) {
	counter, _ := counterOr(counterIn(t), "throttle.api.").(*boundedCounter)
	counter.names = flooded(t)
	got := make([]int, 0, 4)

	for _, client := range []string{"10.0.0.0", "203.0.113.7", "203.0.200.1", "203.1.0.1"} {
		count, _ := counter.Hit(t.Context(), "throttle.api."+client, time.Hour)
		got = append(got, count)
	}

	if !slices.Equal(got, []int{1, 1, 2, 1}) {
		t.Errorf("counts of a known client, then of two in a /16 and one in another = %v, want 1, 1, 2, 1", got)
	}
}
