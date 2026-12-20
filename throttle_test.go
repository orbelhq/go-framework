package orbel_test

import (
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func TestThrottleAnswers429BeyondTheLimit(t *testing.T) {
	t.Setenv("CACHE_PATH", t.TempDir())

	client := orbeltest.New(t, func() *orbel.App {
		app := api()
		app.Use(orbel.Throttle(app.Cache, 2, time.Hour))

		return app
	})

	client.Get("/v1/users").AssertOk().AssertHeader("RateLimit-Limit", "2").AssertHeader("RateLimit-Remaining", "1")
	client.Get("/v1/missing").AssertNotFound().AssertHeader("RateLimit-Remaining", "0")

	limited := client.Get("/v1/users").AssertStatus(429).AssertHeader("RateLimit-Remaining", "0").
		AssertHeader("Content-Type", "application/problem+json")
	reset := limited.Recorder.Header().Get("RateLimit-Reset")

	limited.AssertHeader("Retry-After", reset).AssertJSONPath("detail", "Retry in "+reset+" seconds.")
	client.Get("/health").AssertOk().AssertHeader("RateLimit-Limit", "")
}
