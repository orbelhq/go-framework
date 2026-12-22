package orbel_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func TestThrottleAnswers429BeyondTheLimit(t *testing.T) {
	client := orbeltest.New(t, quota{requests: 2}.build)

	want(t, client.Get("/v1/users"), http.StatusOK, header("RateLimit-Limit", "2"), header("RateLimit-Remaining", "1"))
	want(t, client.Get("/v1/missing"), http.StatusNotFound, header("RateLimit-Remaining", "0"))
	want(
		t,
		client.Get("/v1/users"),
		http.StatusTooManyRequests,
		header("RateLimit-Remaining", "0"),
		header("Content-Type", "application/problem+json"),
		retriesWithinAnHour,
	)
	want(t, client.Get("/health"), http.StatusOK, header("RateLimit-Limit", ""))
}

func TestThrottleCountsConcurrentRequests(t *testing.T) {
	var wait sync.WaitGroup

	burst := &burst{client: orbeltest.New(t, quota{requests: 5}.build)}

	for range 20 {
		wait.Go(burst.get)
	}

	wait.Wait()

	if limited := burst.limited.Load(); limited != 15 {
		t.Errorf("%d of 20 concurrent requests were limited, want 15", limited)
	}
}

// retriesWithinAnHour checks that RateLimit-Reset is the seconds left in an hour window, given again by Retry-After
// and by the detail of the problem.
func retriesWithinAnHour(t *testing.T, res *orbeltest.Response) {
	t.Helper()

	reset := res.Header.Get("RateLimit-Reset")
	want(t, res, 0, header("Retry-After", reset), body("detail", "Retry in "+reset+" seconds."))

	if seconds, _ := strconv.Atoi(reset); seconds < 1 || seconds > 3600 {
		t.Errorf("RateLimit-Reset = %q, want the seconds left in the hour window", reset)
	}
}

// burst sends requests at the same time and counts those the throttle limits.
type burst struct {
	client  *orbeltest.Client
	limited atomic.Int64
}

func (b *burst) get() {
	if b.client.Get("/v1/users").Status == http.StatusTooManyRequests {
		b.limited.Add(1)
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

// quota builds the test API with a throttle of requests per hour for each client, counted by rates when set.
type quota struct {
	requests int
	rates    orbel.RateCounter
}

func (q quota) build(cfg orbel.Config) (*orbel.App, error) {
	if q.rates != nil {
		cfg.RateCounter = q.rates
	}

	app, err := api(cfg)
	if err != nil {
		return nil, err
	}

	app.Use(app.Throttle("api", q.requests, time.Hour))

	return app, nil
}

func TestThrottleCountsWithTheRateCounterOfTheApp(t *testing.T) {
	shared := &counter{count: 3}
	client := orbeltest.New(t, quota{2, shared}.build)

	want(t, client.Get("/v1/users"), http.StatusTooManyRequests, header("RateLimit-Remaining", "0"))

	keys := strings.Join(shared.keys, "\n")
	got := []any{len(shared.keys), strings.HasPrefix(keys, "throttle.api."), strings.HasSuffix(keys, " 1h0m0s")}

	if !reflect.DeepEqual(got, []any{1, true, true}) {
		t.Errorf("keys = %v, want one key of the first Throttle, in a window of an hour", shared.keys)
	}
}

func TestThrottleAnswers500WhenTheCounterFails(t *testing.T) {
	client := orbeltest.New(t, quota{2, &counter{err: errors.New("the store is down")}}.build)

	want(t, client.Get("/v1/users"), http.StatusInternalServerError, header("RateLimit-Limit", ""))
}

func TestThrottleCountsEachClientBehindATrustedProxy(t *testing.T) {
	direct := orbeltest.New(t, quota{requests: 1}.build)

	want(t, direct.Get("/v1/users", "X-Forwarded-For", "198.51.100.1"), http.StatusOK)
	want(t, direct.Get("/v1/users", "X-Forwarded-For", "198.51.100.2"), http.StatusTooManyRequests)

	t.Setenv("TRUSTED_PROXIES", "192.0.2.0/24")

	proxied := orbeltest.New(t, quota{requests: 1}.build)

	want(t, proxied.Get("/v1/users", "X-Forwarded-For", "198.51.100.1"), http.StatusOK)
	want(t, proxied.Get("/v1/users", "X-Forwarded-For", "198.51.100.2"), http.StatusOK)
	want(t, proxied.Get("/v1/users", "X-Forwarded-For", "198.51.100.1"), http.StatusTooManyRequests)
}

func TestThrottleCountsAnIPv6NetworkAsOneClient(t *testing.T) {
	t.Setenv("TRUSTED_PROXIES", "192.0.2.0/24")

	client := orbeltest.New(t, quota{requests: 1}.build)

	want(t, client.Get("/v1/users", "X-Forwarded-For", "2001:db8:1:2::1"), http.StatusOK)
	want(t, client.Get("/v1/users", "X-Forwarded-For", "2001:db8:1:2:ffff::9"), http.StatusTooManyRequests)
	want(t, client.Get("/v1/users", "X-Forwarded-For", "2001:db8:1:3::1"), http.StatusOK)
	want(t, client.Get("/v1/users", "X-Forwarded-For", "::ffff:198.51.100.1"), http.StatusOK)
	want(t, client.Get("/v1/users", "X-Forwarded-For", "198.51.100.2"), http.StatusOK)
}

func TestAThrottleThatCannotCountPanicsWhenDeclared(t *testing.T) {
	for _, bad := range []badThrottle{
		{"name not snake_case", "Login", 5, time.Minute},
		{"empty name", "", 5, time.Minute},
		{"name taken with another window", "api", 1, time.Minute},
		{"name taken with other requests", "api", 5, time.Hour},
		{"no request", "login", 0, time.Minute},
		{"window under a second", "login", 5, time.Millisecond},
		{"window not in seconds", "login", 5, 1500 * time.Millisecond},
	} {
		t.Run(bad.name, bad.panics)
	}
}

// badThrottle is a throttle that Throttle refuses to declare.
type badThrottle struct {
	name     string
	throttle string
	requests int
	window   time.Duration
}

// panics fails the test unless declaring the throttle panics.
func (bad badThrottle) panics(t *testing.T) {
	app := built(t, quota{requests: 1}.build)

	defer bad.recovered(t)

	app.Throttle(bad.throttle, bad.requests, bad.window)
}

// recovered fails the test unless the declaration of the throttle panicked.
func (bad badThrottle) recovered(t *testing.T) {
	t.Helper()

	if recover() == nil {
		t.Errorf("Throttle(%q, %d, %v) did not panic", bad.throttle, bad.requests, bad.window)
	}
}

// throttled is the API of the routes behind a Throttle of app.Use, of a number of requests an hour.
func throttled(routes func(r *orbel.Router, app *orbel.App), requests int) func(cfg orbel.Config) (*orbel.App, error) {
	return func(cfg orbel.Config) (*orbel.App, error) {
		app, err := versioned(routes)(cfg)
		if err != nil {
			return nil, err
		}

		app.Use(app.Throttle("api", requests, time.Hour))

		return app, nil
	}
}

func TestThrottleCountsAToolCallOnce(t *testing.T) {
	client := orbeltest.New(t, throttled(userTools, 2))

	want(t, callTool(client, "get_v1_users", nil), http.StatusOK, header("RateLimit-Remaining", "1"),
		body("result.isError", false))
	want(t, callTool(client, "get_v1_users", nil), http.StatusOK, header("RateLimit-Remaining", "0"),
		body("result.isError", false))
	want(t, client.Get("/v1/users"), http.StatusTooManyRequests)
}

// loginTool is a tool whose route has a Throttle of its own, of one request an hour.
func loginTool(r *orbel.Router, app *orbel.App) {
	orbel.Post(r, "/login", func(*orbel.Request, orbel.None) (any, error) { return nil, nil }).
		Use(app.Throttle("login", 1, time.Hour)).MCP()
}

func TestEachThrottleCountsAToolCallOnce(t *testing.T) {
	client := orbeltest.New(t, throttled(loginTool, 3))

	want(t, callTool(client, "post_v1_login", nil), http.StatusOK, header("RateLimit-Remaining", "2"),
		body("result.isError", false))
	want(t, callTool(client, "post_v1_login", nil), http.StatusOK, header("RateLimit-Remaining", "1"),
		body("result.isError", true), body("result.structuredContent.status", 429))
}
