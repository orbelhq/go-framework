package orbel_test

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework"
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

	want(t, client.Get("/v1/users"), http.StatusOK, header("RateLimit-Limit", "2"), header("RateLimit-Remaining", "1"))
	want(t, client.Get("/v1/missing"), http.StatusNotFound, header("RateLimit-Remaining", "0"))

	limited := client.Get("/v1/users")
	want(t, limited, 429, header("RateLimit-Remaining", "0"), header("Content-Type", "application/problem+json"))
	reset := limited.Header.Get("RateLimit-Reset")

	want(t, limited, 0, header("Retry-After", reset), body("detail", "Retry in "+reset+" seconds."))

	if seconds, err := strconv.Atoi(reset); err != nil || seconds < 1 || seconds > 3600 {
		t.Errorf("RateLimit-Reset = %q, want the seconds left in the hour window", reset)
	}
	want(t, client.Get("/health"), http.StatusOK, header("RateLimit-Limit", ""))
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
			if app.Get("/v1/users").Status == 429 {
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

// counter is a RateCounter of a test: it gives the count it is told, or its error, and keeps the keys it saw.
type counter struct {
	count int
	err   error
	keys  []string
}

func (c *counter) Hit(_ context.Context, key string, window time.Duration) (int, error) {
	c.keys = append(c.keys, key+" "+window.String())

	return c.count, c.err
}

func throttledBy(rates orbel.RateCounter) func() (*orbel.App, error) {
	return func() (*orbel.App, error) {
		app, err := api()

		if err != nil {
			return nil, err
		}

		app.RateCounter = rates
		app.Use(app.Throttle(2, time.Hour))

		return app, nil
	}
}

func TestThrottleCountsWithTheRateCounterOfTheApp(t *testing.T) {
	shared := &counter{count: 3}
	client := orbeltest.New(t, throttledBy(shared))

	want(t, client.Get("/v1/users"), http.StatusTooManyRequests, header("RateLimit-Remaining", "0"))

	if len(shared.keys) != 1 || !strings.HasPrefix(shared.keys[0], "throttle.1.") ||
		!strings.HasSuffix(shared.keys[0], " 1h0m0s") {
		t.Errorf("keys = %v, want one key of the first Throttle, in a window of an hour", shared.keys)
	}
}

func TestThrottleAnswers500WhenTheCounterFails(t *testing.T) {
	client := orbeltest.New(t, throttledBy(&counter{err: errors.New("the store is down")}))

	want(t, client.Get("/v1/users"), http.StatusInternalServerError, header("RateLimit-Limit", ""))
}

func TestThrottleCountsEachClientBehindATrustedProxy(t *testing.T) {
	direct := orbeltest.New(t, throttled)

	want(t, direct.Get("/v1/users", "X-Forwarded-For", "198.51.100.1"), http.StatusOK)
	want(t, direct.Get("/v1/users", "X-Forwarded-For", "198.51.100.2"), http.StatusTooManyRequests)

	t.Setenv("TRUSTED_PROXIES", "192.0.2.0/24")

	proxied := orbeltest.New(t, throttled)

	want(t, proxied.Get("/v1/users", "X-Forwarded-For", "198.51.100.1"), http.StatusOK)
	want(t, proxied.Get("/v1/users", "X-Forwarded-For", "198.51.100.2"), http.StatusOK)
	want(t, proxied.Get("/v1/users", "X-Forwarded-For", "198.51.100.1"), http.StatusTooManyRequests)
}

func TestThrottleCountsAnIPv6NetworkAsOneClient(t *testing.T) {
	t.Setenv("TRUSTED_PROXIES", "192.0.2.0/24")

	client := orbeltest.New(t, throttled)

	want(t, client.Get("/v1/users", "X-Forwarded-For", "2001:db8:1:2::1"), http.StatusOK)
	want(t, client.Get("/v1/users", "X-Forwarded-For", "2001:db8:1:2:ffff::9"), http.StatusTooManyRequests)
	want(t, client.Get("/v1/users", "X-Forwarded-For", "2001:db8:1:3::1"), http.StatusOK)
	want(t, client.Get("/v1/users", "X-Forwarded-For", "::ffff:198.51.100.1"), http.StatusOK)
	want(t, client.Get("/v1/users", "X-Forwarded-For", "198.51.100.2"), http.StatusOK)
}

func TestAWrongTrustedProxyIsAnError(t *testing.T) {
	t.Setenv("TRUSTED_PROXIES", "proxy.local")

	if _, err := orbel.New(); err == nil {
		t.Error("New accepted TRUSTED_PROXIES=proxy.local")
	}
}

// throttled is the test API with one request per hour for each client.
func throttled() (*orbel.App, error) {
	app, err := api()

	if err != nil {
		return nil, err
	}

	app.Use(app.Throttle(1, time.Hour))

	return app, nil
}
