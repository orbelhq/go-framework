package orbel_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/cache"
	"github.com/orbelhq/go-framework/orbeltest"
)

func TestThrottleAnswers429BeyondTheLimit(t *testing.T) {
	t.Setenv("CACHE_PATH", t.TempDir())

	client := orbeltest.New(t, func() (*orbel.App, error) {
		app, err := api()

		if err != nil {
			return nil, err
		}

		app.Use(app.Throttle(2, time.Hour))

		return app, nil
	})

	client.Get("/v1/users").AssertOK().AssertHeader("RateLimit-Limit", "2").AssertHeader("RateLimit-Remaining", "1")
	client.Get("/v1/missing").AssertNotFound().AssertHeader("RateLimit-Remaining", "0")

	limited := client.Get("/v1/users").AssertStatus(429).AssertHeader("RateLimit-Remaining", "0").
		AssertHeader("Content-Type", "application/problem+json")
	reset := limited.Recorder.Header().Get("RateLimit-Reset")

	limited.AssertHeader("Retry-After", reset).AssertJSONPath("detail", "Retry in "+reset+" seconds.")
	client.Get("/health").AssertOK().AssertHeader("RateLimit-Limit", "")
}

func TestThrottleCountsConcurrentRequests(t *testing.T) {
	app := orbeltest.New(t, func() (*orbel.App, error) {
		app, err := api()

		if err != nil {
			return nil, err
		}

		app.Use(app.Throttle(5, time.Hour))

		return app, nil
	})

	var wait sync.WaitGroup
	var lock sync.Mutex
	limited := 0

	for range 20 {
		wait.Go(func() {
			if app.Get("/v1/users").Recorder.Code == 429 {
				lock.Lock()
				limited++
				lock.Unlock()
			}
		})
	}

	wait.Wait()

	if limited != 15 {
		t.Errorf("%d of 20 concurrent requests were limited, want 15", limited)
	}
}

func TestThrottleKeepsOneEntryPerClient(t *testing.T) {
	client := orbeltest.New(t, func() (*orbel.App, error) {
		app, err := api()

		if err != nil {
			return nil, err
		}

		app.Use(app.Throttle(5, time.Second))

		return app, nil
	})

	dir := os.Getenv("CACHE_PATH")
	client.Get("/v1/users").AssertOK()
	time.Sleep(1100 * time.Millisecond)
	client.Get("/v1/users").AssertOK().AssertHeader("RateLimit-Remaining", "4")

	if files, _ := filepath.Glob(filepath.Join(dir, "*.json")); len(files) != 1 {
		t.Errorf("cache files = %v, want one", files)
	}
}

func TestThrottleAnswers500WhenTheCacheFails(t *testing.T) {
	file := filepath.Join(t.TempDir(), "cache")

	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	client := orbeltest.New(t, func() (*orbel.App, error) {
		app, err := api()

		if err != nil {
			return nil, err
		}

		app.Cache = cache.New(file)
		app.Use(app.Throttle(2, time.Hour))

		return app, nil
	})

	client.Get("/v1/users").AssertStatus(500).AssertHeader("RateLimit-Limit", "")
}
