package orbel_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/orbeltest"
)

func TestThrottleAnswers429BeyondTheLimit(t *testing.T) {
	client := orbeltest.New(t, throttled(2))

	want(t, client.Get("/v1/users"), status(http.StatusOK), header("RateLimit-Policy", `"2-per-3600s";q=2;w=3600`),
		remaining("1"))
	want(t, client.Get("/v1/missing"), status(http.StatusNotFound), remaining("0"))
	want(
		t,
		client.Get("/v1/users"),
		status(http.StatusTooManyRequests),
		remaining("0"),
		header("Content-Type", "application/problem+json"),
		retriesWithinAnHour,
	)
	want(t, client.Get("/health"), status(http.StatusOK), header("RateLimit-Policy", ""))
}

func TestThrottleCountsConcurrentRequests(t *testing.T) {
	var wait sync.WaitGroup

	burst := &burst{client: orbeltest.New(t, throttled(5))}

	for range 20 {
		wait.Go(burst.get)
	}

	wait.Wait()

	if limited := burst.limited.Load(); limited != 15 {
		t.Errorf("%d of 20 concurrent requests were limited, want 15", limited)
	}
}

// limits read the RateLimit header of a throttle: what is left, and the seconds until its window ends.
var limits = regexp.MustCompile(`^"\d+-per-\d+s";a=(\d+);w=(\d+)$`)

// innermost is what is left of the limit of the innermost throttle, and the seconds until its window ends.
func innermost(res *orbeltest.Response) (left, reset string) {
	listed := res.Header.Values("RateLimit")
	if len(listed) == 0 {
		return "", ""
	}

	read := limits.FindStringSubmatch(listed[len(listed)-1])
	if read == nil {
		return "", ""
	}

	return read[1], read[2]
}

// remaining checks how many requests the innermost throttle still takes.
func remaining(want string) check {
	return func(t *testing.T, res *orbeltest.Response) {
		t.Helper()

		if left, _ := innermost(res); left != want {
			t.Errorf("RateLimit = %q, want %s requests left", res.Header.Values("RateLimit"), want)
		}
	}
}

// retriesWithinAnHour checks that RateLimit gives the seconds left in an hour window, given again by Retry-After
// and by the detail of the problem.
func retriesWithinAnHour(t *testing.T, res *orbeltest.Response) {
	t.Helper()

	_, reset := innermost(res)
	want(t, res, header("Retry-After", reset), body("detail", "Retry in "+reset+" seconds."))

	if seconds, _ := strconv.Atoi(reset); seconds < 1 || seconds > 3600 {
		t.Errorf("RateLimit resets in %q, want the seconds left in the hour window", reset)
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

// throttled is the API of the tests with a throttle of requests per hour for each client.
func throttled(requests int) func(app *orbel.App) {
	return func(app *orbel.App) {
		app.Use(app.Throttle(requests, time.Hour))
		api(app)
	}
}

// countedBy counts the requests of the throttles with the counter.
func countedBy(counter orbel.RateCounter) func(cfg *orbel.Config) {
	return func(cfg *orbel.Config) { cfg.RateCounter = counter }
}

// proxied trusts the proxy that the requests of a test come from.
func proxied(cfg *orbel.Config) {
	cfg.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
}

func TestThrottleCountsWithTheRateCounterOfTheApp(t *testing.T) {
	shared := &counter{count: 3}
	client := orbeltest.New(t, throttled(2), countedBy(shared))

	want(t, client.Get("/v1/users"), status(http.StatusTooManyRequests), remaining("0"))

	keys := strings.Join(shared.keys, "\n")
	got := []any{len(shared.keys), strings.HasPrefix(keys, "throttle.1."), strings.HasSuffix(keys, " 1h0m0s")}

	if !reflect.DeepEqual(got, []any{1, true, true}) {
		t.Errorf("keys = %v, want one key of the first Throttle, in a window of an hour", shared.keys)
	}
}

func TestThrottleAnswers500WhenTheCounterFails(t *testing.T) {
	client := orbeltest.New(t, throttled(2), countedBy(&counter{err: errors.New("the store is down")}))

	want(t, client.Get("/v1/users"), status(http.StatusInternalServerError), header("RateLimit-Policy", ""))
}

func TestThrottleCountsEachClientBehindATrustedProxy(t *testing.T) {
	direct := orbeltest.New(t, throttled(1))

	want(t, direct.Get("/v1/users", "X-Forwarded-For", "198.51.100.1"), status(http.StatusOK))
	want(t, direct.Get("/v1/users", "X-Forwarded-For", "198.51.100.2"), status(http.StatusTooManyRequests))

	forwarded := orbeltest.New(t, throttled(1), proxied)

	want(t, forwarded.Get("/v1/users", "X-Forwarded-For", "198.51.100.1"), status(http.StatusOK))
	want(t, forwarded.Get("/v1/users", "X-Forwarded-For", "198.51.100.2"), status(http.StatusOK))
	want(t, forwarded.Get("/v1/users", "X-Forwarded-For", "198.51.100.1"), status(http.StatusTooManyRequests))
}

func TestThrottleCountsAnIPv6NetworkAsOneClient(t *testing.T) {
	client := orbeltest.New(t, throttled(1), proxied)

	want(t, client.Get("/v1/users", "X-Forwarded-For", "2001:db8:1:2::1"), status(http.StatusOK))
	want(t, client.Get("/v1/users", "X-Forwarded-For", "2001:db8:1:2:ffff::9"), status(http.StatusTooManyRequests))
	want(t, client.Get("/v1/users", "X-Forwarded-For", "2001:db8:1:3::1"), status(http.StatusOK))
	want(t, client.Get("/v1/users", "X-Forwarded-For", "::ffff:198.51.100.1"), status(http.StatusOK))
	want(t, client.Get("/v1/users", "X-Forwarded-For", "198.51.100.2"), status(http.StatusOK))
}

func TestAThrottleThatCannotCountStopsTheStart(t *testing.T) {
	for _, wrong := range []struct {
		requests int
		window   time.Duration
	}{{0, time.Minute}, {5, 0}, {5, -time.Second}, {5, time.Millisecond}, {5, 1500 * time.Millisecond}} {
		got := refusal(t, func(app *orbel.App) { app.Throttle(wrong.requests, wrong.window) })

		holdsAll(t, got, fmt.Sprintf("not %d in %v", wrong.requests, wrong.window))
	}
}

// login is an API with a throttle of its own on the login, under the one of the API.
func login(app *orbel.App) {
	app.Use(app.Throttle(10, time.Minute))
	app.Version(1, orbel.Routes{
		orbel.Post("/login", ok).Use(app.Throttle(2, time.Minute)).MCP(),
		orbel.Get("/home", ok),
	})
}

func TestEachThrottleCountsOnItsOwn(t *testing.T) {
	client := orbeltest.New(t, login)

	want(t, client.Post("/v1/login", nil), status(http.StatusOK), remaining("1"))
	want(t, client.Post("/v1/login", nil), status(http.StatusOK), remaining("0"),
		values("RateLimit-Policy", `"10-per-60s";q=10;w=60`, `"2-per-60s";q=2;w=60`))
	want(t, client.Post("/v1/login", nil), status(http.StatusTooManyRequests))
	want(t, client.Get("/v1/home"), status(http.StatusOK), remaining("6"))
}

func TestEachThrottleCountsAToolCallOnce(t *testing.T) {
	client := orbeltest.New(t, login)

	for _, left := range []string{"9", "8"} {
		want(t, callTool(client, "post_v1_login", nil), status(http.StatusOK), remaining(left),
			body("result.isError", false))
	}

	want(t, callTool(client, "post_v1_login", nil), status(http.StatusOK), remaining("7"),
		body("result.isError", true), body("result.structuredContent.status", 429))
}

// sharedLogin is an API whose two versions, and a group, are behind one throttle.
func sharedLogin(app *orbel.App) {
	guard := app.Throttle(2, time.Minute)
	routes := orbel.Routes{orbel.Group("/admin").Use(guard).Routes(orbel.Post("/login", ok).Use(guard))}
	app.Version(1, routes)
	app.Version(2, routes)
}

func TestAThrottleThatTwoVersionsShareCountsOneTotal(t *testing.T) {
	client := orbeltest.New(t, sharedLogin)

	want(t, client.Post("/v1/admin/login", nil), status(http.StatusOK), remaining("1"))
	want(t, client.Post("/v2/admin/login", nil), status(http.StatusOK), remaining("0"))
	want(t, client.Post("/v1/admin/login", nil), status(http.StatusTooManyRequests))
}

func TestTwoThrottlesOfOnePolicyListItOnce(t *testing.T) {
	client := orbeltest.New(t, func(app *orbel.App) {
		app.Use(app.Throttle(5, time.Minute))
		app.Version(1, orbel.Routes{
			orbel.Post("/login", ok).Use(app.Throttle(5, time.Minute)), orbel.Get("/home", ok),
		})
	})
	want(t, client.Get("/v1/home"), status(http.StatusOK), remaining("4"))

	// The throttle of the login counted one request, that of the API two.
	want(t, client.Post("/v1/login", nil), status(http.StatusOK), remaining("4"),
		values("RateLimit-Policy", `"5-per-60s";q=5;w=60`))
}
