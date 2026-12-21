package orbel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/orbelhq/go-framework/problem"
)

// RateCounter counts the requests of the clients of Throttle in fixed windows of time. The default counts in the
// memory of the process, which is exact for one instance of the API; for several instances behind a load balancer,
// set App.RateCounter to a counter on a store they share, such as Redis.
type RateCounter interface {
	// Hit adds a request of key to the current window of that length, counted from the Unix epoch, and returns
	// the requests of key in that window.
	Hit(ctx context.Context, key string, window time.Duration) (int, error)
}

// Throttle limits each client, by IP address, to a number of requests per window: app.Use(app.Throttle(60,
// time.Minute)), or on one route: r.Post("/login", auth.Login).Use(app.Throttle(5, time.Minute)). Each Throttle
// counts on its own. Behind a load balancer, TRUSTED_PROXIES names it, so that each client is counted by its own
// address from X-Forwarded-For; an IPv6 client is counted by its /64 network. Beyond the limit, the API answers 429
// with Retry-After. Every response carries the RateLimit-Limit, RateLimit-Remaining and RateLimit-Reset headers.
// The requests are counted by App.RateCounter, or in memory when it is nil; when the counter fails, the request
// answers 500 and the error is logged.
func (a *App) Throttle(requests int, window time.Duration) Middleware {
	a.throttles++
	limit := &limiter{
		app: a, requests: requests, window: max(window.Truncate(time.Second), time.Second),
		name: fmt.Sprintf("throttle.%d.", a.throttles), memory: &memoryCounter{},
	}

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
	if l.app.RateCounter != nil {
		return l.app.RateCounter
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
	writeJSON(w, r, http.StatusTooManyRequests, "application/problem+json",
		problem.New(http.StatusTooManyRequests, "Retry in "+reset+" seconds.").Body())
}

// client is a hash of the IP address of the client, so that no address is written in the cache. An IPv6 client
// is counted by its /64 network, the smallest block a provider hands out, so that it cannot get a new counter by
// changing its address.
func client(address string) string {
	if ip, err := netip.ParseAddr(address); err == nil && ip.Unmap().Is6() {
		network, _ := ip.Prefix(64)
		address = network.String()
	}

	sum := sha256.Sum256([]byte(address))

	return hex.EncodeToString(sum[:])
}
