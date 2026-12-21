package orbel

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/orbelhq/go-framework/internal/noun"
	"github.com/orbelhq/go-framework/problem"
)

// RateCounter counts the requests of the clients of Throttle in fixed windows of time. The default counts in the
// memory of the process, which is exact for one instance of the API; for several instances behind a load balancer,
// set Config.RateCounter to a counter on a store they share, such as Redis. A key holds the IP address of a client,
// or its /64 network, in clear: keep that store as private as the logs of the API.
type RateCounter interface {
	// Hit adds a request of key to the current window of that length, counted from the Unix epoch, and returns
	// the requests of key in that window.
	Hit(ctx context.Context, key string, window time.Duration) (int, error)
}

// Throttle limits each client, by IP address, to a number of requests per window: app.Use(app.Throttle("api", 60,
// time.Minute)), or on one route: r.Post("/login", auth.Login).Use(app.Throttle("login", 5, time.Minute)). The name
// keys the counts of this Throttle, apart from the others, in the counter that instances of the API share: keep it
// when the code moves. Behind a load balancer, TRUSTED_PROXIES names it, so that each client is counted by its own
// address from X-Forwarded-For; an IPv6 client is counted by its /64 network. Beyond the limit, the API answers 429
// with Retry-After. Every response carries the RateLimit-Limit, RateLimit-Remaining and RateLimit-Reset headers.
// The requests are counted by Config.RateCounter, or in memory when it is nil; when the counter fails, the request
// answers 500 and the error is logged. Throttle panics on a name that is not snake_case or already taken, on
// fewer than one request and on a window that is not a whole number of seconds.
func (a *App) Throttle(name string, requests int, window time.Duration) Middleware {
	switch {
	case !noun.IsSnake(name):
		panic(fmt.Sprintf("orbel: the throttle name %q is not snake_case", name))
	case a.throttles[name]:
		panic(fmt.Sprintf("orbel: the throttle %q is declared twice", name))
	case requests < 1:
		panic(fmt.Sprintf("orbel: the throttle %q allows %d requests, fewer than one", name, requests))
	case window < time.Second || window%time.Second != 0:
		panic(fmt.Sprintf("orbel: the window of the throttle %q, %v, is not a whole number of seconds", name, window))
	}

	a.throttles[name] = true
	limit := &limiter{app: a, requests: requests, window: window, name: "throttle." + name + ".", memory: &memoryCounter{}}

	return limit.wrap
}

// limiter is one Throttle: its limit, its window and the counter of its clients when the app has none.
type limiter struct {
	app      *App
	name     string
	requests int
	window   time.Duration
	memory   *memoryCounter
}

func (l *limiter) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count, err := l.counter().Hit(r.Context(), l.name+client(l.app.clientIP(r)), l.window)
		if err != nil {
			l.app.writeError(w, r, fmt.Errorf("throttle: %w", err))

			return
		}

		seconds := int64(l.window / time.Second)
		reset := strconv.FormatInt(seconds-time.Now().Unix()%seconds, 10)
		setRateLimit(w.Header(), l.requests, count, reset)

		if count > l.requests {
			tooMany(w, r, reset)

			return
		}

		next.ServeHTTP(w, r)
	})
}

func (l *limiter) counter() RateCounter {
	if l.app.config.RateCounter != nil {
		return l.app.config.RateCounter
	}

	return l.memory
}

// memoryCounter counts the requests of one Throttle in the memory of the process. It keeps the counts of the
// current window only: a new window starts them again and frees the old ones.
type memoryCounter struct {
	lock    sync.Mutex
	current int64
	counts  map[string]int
}

func (c *memoryCounter) Hit(_ context.Context, key string, window time.Duration) (int, error) {
	current := time.Now().UnixNano() / int64(window)

	c.lock.Lock()
	defer c.lock.Unlock()

	if c.counts == nil || current != c.current {
		c.current, c.counts = current, map[string]int{}
	}

	c.counts[key]++

	return c.counts[key], nil
}

func setRateLimit(header http.Header, requests, count int, reset string) {
	header.Set("RateLimit-Limit", strconv.Itoa(requests))
	header.Set("RateLimit-Remaining", strconv.Itoa(max(requests-count, 0)))
	header.Set("RateLimit-Reset", reset)
}

func tooMany(w http.ResponseWriter, r *http.Request, reset string) {
	w.Header().Set("Retry-After", reset)
	writeProblem(w, r, problem.New(http.StatusTooManyRequests, "Retry in "+reset+" seconds."))
}

// client is the key of the client in the counter: its IP address. An IPv6 client is counted by its /64 network,
// the smallest block a provider hands out, so that it cannot get a new counter by changing its address.
func client(address netip.Addr) string {
	if address.Is6() {
		network, _ := address.Prefix(64)

		return network.String()
	}

	return address.String()
}
