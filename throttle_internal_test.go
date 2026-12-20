package orbel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/cache"
)

func TestAHitOfANewWindowStartsTheCountAgain(t *testing.T) {
	counter := &hitCounter{cache: cache.New(t.TempDir())}

	if err := counter.cache.Set(t.Context(), "client", hits{Window: 1, Count: 100}, time.Minute); err != nil {
		t.Fatal(err)
	}

	if count, err := counter.add(t.Context(), "client", 2, 60); err != nil || count != 1 {
		t.Errorf("add in a new window = %d, %v, want 1", count, err)
	}

	if count, _ := counter.add(t.Context(), "client", 2, 60); count != 2 {
		t.Errorf("add in the same window = %d, want 2", count)
	}
}

func TestTheHitsExpireWithTheirWindow(t *testing.T) {
	dir := t.TempDir()
	counter := &hitCounter{cache: cache.New(dir)}

	if _, err := counter.add(t.Context(), "client", 1, 60); err != nil {
		t.Fatal(err)
	}

	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))

	if len(files) != 1 {
		t.Fatalf("files = %v, want one entry", files)
	}

	content, _ := os.ReadFile(filepath.Clean(files[0]))

	var stored struct {
		Expires time.Time `json:"expires"`
	}

	if err := json.Unmarshal(content, &stored); err != nil || time.Until(stored.Expires) <= 59*time.Second ||
		time.Until(stored.Expires) > time.Minute {
		t.Errorf("the entry expires at %v, want in one minute", stored.Expires)
	}
}
