package orbel

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/orbelhq/go-framework/internal/noun"
	"github.com/orbelhq/go-framework/problem"
)

// RateCounter counts the requests of the clients of Throttle in fixed windows of time. The default counts in the
// memory of the process, which is exact for one instance of the API; for several instances behind a load balancer,
// set Config.RateCounter to a counter on a store they share, such as Redis. In memory, beyond 100,000 clients in a
// window, the new ones are counted by network, /16 in IPv4 and /48 in IPv6: that bounds the memory. Stopping a flood
// is the work of what stands in front of the API. A key holds the IP address of a client, or its /64 network, in clear:
// keep that store as private as the logs of the API.
type RateCounter interface {
	// Hit adds a request of key to the current window of that length, counted from the Unix epoch, and returns
	// the requests of key in that window.
	Hit(ctx context.Context, key string, window time.Duration) (int, error)
}

// Throttle limits each client, by IP address, to a number of requests per window: app.Use(app.Throttle("api", 60,
// time.Minute)), or on one route: orbel.Post(r, "/login", auth.Login).Use(app.Throttle("login", 5, time.Minute)). The
// name keys the counts of this Throttle, apart from the others, in the counter that instances of the API share: keep it
// when the code moves. Behind a load balancer, TRUSTED_PROXIES names it, so that each client is counted by its own
// address from X-Forwarded-For; an IPv6 client is counted by its /64 network. Beyond the limit, the API answers 429
// with Retry-After. Every response carries the RateLimit-Limit, RateLimit-Remaining and RateLimit-Reset headers. The
// requests are counted by Config.RateCounter, or in memory when it is nil; when the counter fails, the request answers
// 500 and the error is logged. A request is counted once by a Throttle, also when it runs through it twice: a tool call
// of POST /mcp, with its /mcp request, or a route under a version or a group of the same Throttle. Declared again
// with the same limits, a name is the same Throttle: the routes of a domain that two versions share count one total
// per client; give each version its own name for counts apart. Throttle panics on a name that is not snake_case, on
// fewer than one request, on a window that is not a whole number of seconds and on a name declared again with other
// limits.
func (a *App) Throttle(name string, requests int, window time.Duration) Middleware {
	checkThrottle(name, requests, window)

	return a.limiterOf(name, requests, window).middleware
}

// limiterOf is the limiter of the name, created at its first declaration.
func (a *App) limiterOf(name string, requests int, window time.Duration) *limiter {
	if declared, ok := a.throttles[name]; ok {
		declared.requireLimits(name, requests, window)

		return declared
	}

	prefix := "throttle." + name + "."
	a.throttles[name] = &limiter{
		app: a, requests: requests, window: window, prefix: prefix, counter: counterOr(a.config.RateCounter, prefix),
	}

	return a.throttles[name]
}

// throttleCheck is a check of the arguments of Throttle and the message of its failure.
type throttleCheck struct {
	failed  bool
	message string
}

// checkThrottle panics on the first wrong argument of Throttle.
func checkThrottle(name string, requests int, window time.Duration) {
	checks := []throttleCheck{
		{!noun.IsSnake(name), fmt.Sprintf("the throttle name %q is not snake_case", name)},
		{requests < 1, fmt.Sprintf("the throttle %q allows %d requests, fewer than one", name, requests)},
		{!wholeSeconds(window), fmt.Sprintf("the window of the throttle %q, %v, is not a whole number of seconds",
			name, window)},
	}

	if i := slices.IndexFunc(checks, func(check throttleCheck) bool { return check.failed }); i >= 0 {
		panic("orbel: " + checks[i].message)
	}
}

// wholeSeconds tells whether the window is one second or more, in whole seconds.
func wholeSeconds(window time.Duration) bool {
	return window >= time.Second && window%time.Second == 0
}

// counterOr is the counter, or one in memory for the keys of this prefix when it is nil.
func counterOr(counter RateCounter, prefix string) RateCounter {
	if counter == nil {
		return &memoryCounter{prefix: prefix}
	}

	return counter
}

// limiter is one Throttle: its limit, its window, the prefix of its keys and its counter, that of the app or one
// of its own in memory.
type limiter struct {
	app      *App
	prefix   string
	requests int
	window   time.Duration
	counter  RateCounter
}

// requireLimits panics when the limits differ from those the throttle was declared with.
func (l *limiter) requireLimits(name string, requests int, window time.Duration) {
	if l.requests != requests || l.window != window {
		panic(fmt.Sprintf("orbel: the throttle %q is declared twice with other limits: %d per %v, then %d per %v",
			name, l.requests, l.window, requests, window))
	}
}

// middleware counts each client request once: it marks the request it counted, so that the request goes through
// without being counted again when it comes back, such as a tool call in the context of its /mcp request.
func (l *limiter) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if l.counted(r) || l.admit(w, r) {
			next.ServeHTTP(w, l.marked(r))
		}
	})
}

// counted tells whether this limiter already counted the request.
func (l *limiter) counted(r *http.Request) bool {
	return r.Context().Value(l) != nil
}

// marked is the request with the mark of this limiter.
func (l *limiter) marked(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), l, true))
}

// admit counts the request and tells whether it is within the limit. It sets the RateLimit headers, and answers 429
// beyond the limit or 500 when the counter fails.
func (l *limiter) admit(w http.ResponseWriter, r *http.Request) bool {
	count, err := l.counter.Hit(r.Context(), l.prefix+clientKey(l.app.clientIP(r)), l.window)

	if err != nil {
		return l.refuse(w, r, fmt.Errorf("throttle: %w", err))
	}

	reset := l.reset()
	setRateLimit(w.Header(), l.requests, count, reset)

	if count > l.requests {
		return l.refuse(w, r, problem.New(http.StatusTooManyRequests, "Retry in "+reset+" seconds.").
			WithHeader("Retry-After", reset))
	}

	return true
}

// reset is the number of seconds until the current window ends.
func (l *limiter) reset() string {
	seconds := int64(l.window / time.Second)

	return strconv.FormatInt(seconds-time.Now().Unix()%seconds, 10)
}

func (l *limiter) refuse(w http.ResponseWriter, r *http.Request, err error) bool {
	l.app.writeError(w, r, err)

	return false
}

// maxClients is the most clients that a memory counter keeps apart in a window, then the most networks: a flood of
// addresses cannot grow the memory of the process without end.
const maxClients = 100_000

// overflowKey is the key of the clients beyond maxClients and as many networks.
const overflowKey = "overflow"

// memoryCounter counts the requests of one Throttle in the memory of the process. It keeps the counts of the
// current window only: a new window starts them again and frees the old ones. Once a window counts maxClients, a new
// client is counted with those of its network, which the flood of another network does not touch.
type memoryCounter struct {
	// prefix starts each key, before the address of the client.
	prefix   string
	mu       sync.Mutex
	current  int64
	clients  map[string]int
	networks map[string]int
}

func (c *memoryCounter) Hit(_ context.Context, key string, window time.Duration) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.startWindow(time.Now().UnixNano() / int64(window))
	counts, key := c.place(key)
	counts[key]++

	return counts[key], nil
}

// place is where the client of the key is counted: apart, or with its network once the window counts maxClients.
func (c *memoryCounter) place(key string) (counts map[string]int, name string) {
	if hasRoom(c.clients, key) {
		return c.clients, key
	}

	return c.networks, c.networkKey(key)
}

// startWindow forgets the counts of a window that ended.
func (c *memoryCounter) startWindow(current int64) {
	if c.clients != nil && current == c.current {
		return
	}

	c.current, c.clients, c.networks = current, map[string]int{}, map[string]int{}
}

// networkKey is the network of the client of the key, or overflowKey once the window counts too many networks.
func (c *memoryCounter) networkKey(key string) string {
	if network := networkOf(strings.TrimPrefix(key, c.prefix)); hasRoom(c.networks, network) {
		return network
	}

	return overflowKey
}

// hasRoom tells whether the counts hold the key, or can take a new one.
func hasRoom(counts map[string]int, key string) bool {
	_, known := counts[key]

	return known || len(counts) < maxClients
}

// networkOf is the network of a client as clientKey writes it: the /16 of an IPv4 address, the /48 of an IPv6 one.
func networkOf(client string) string {
	if site, err := netip.ParsePrefix(client); err == nil {
		return netip.PrefixFrom(site.Addr(), 48).Masked().String()
	}

	address, _ := netip.ParseAddr(client)

	return netip.PrefixFrom(address, 16).Masked().String()
}

func setRateLimit(header http.Header, requests, count int, reset string) {
	header.Set("RateLimit-Limit", strconv.Itoa(requests))
	header.Set("RateLimit-Remaining", strconv.Itoa(max(requests-count, 0)))
	header.Set("RateLimit-Reset", reset)
}

// clientKey is the key of the client in the counter: its IP address. An IPv6 client is counted by its /64 network,
// the smallest block a provider hands out, so that it cannot get a new counter by changing its address.
func clientKey(address netip.Addr) string {
	if address.Is6() {
		network, _ := address.Prefix(64)

		return network.String()
	}

	return address.String()
}
