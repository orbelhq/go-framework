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

	"github.com/orbelhq/go-framework/v3/problem"
)

// RateCounter counts the requests of the clients of Throttle in fixed windows of time. The default counts in the
// memory of the process, which is exact for one instance of the API; for several instances behind a load balancer,
// give App.RateCounter one that they share, NewDatabaseCounter or your own, such as Redis. In memory, beyond 100,000
// clients in a window, the new ones are counted by network, /16 in IPv4 and /48 in IPv6: that bounds the memory.
// Stopping a flood is the work of what stands in front of the API. A key holds the IP address of a client, or its /64
// network, in clear: keep that store as private as the logs of the API.
type RateCounter interface {
	// Hit adds a request of key to the current window of that length, counted from the Unix epoch, and returns
	// the requests of key in that window.
	Hit(ctx context.Context, key string, window time.Duration) (int, error)
}

// Throttle limits each client, by IP address, to a number of requests per window: app.Use(app.Throttle(60,
// time.Minute)), or on one route: orbel.Post("/sessions", sessions.Create).Use(app.Throttle(5, time.Minute)). Each
// Throttle has its own count: give one value to several routes for one count among them. Behind a load balancer,
// TRUSTED_PROXIES names it, so that each client is counted by its own address from X-Forwarded-For; an IPv6 client is
// counted by its /64 network. Beyond the limit, the API answers 429 with Retry-After. Every response carries the
// limit in RateLimit-Policy, and what is left of it in RateLimit. The requests are counted by Config.RateCounter, or
// in memory when it is nil; when the counter fails, the request answers 500 and the error is logged. A request is
// counted once by a Throttle, also when it runs through it twice. Fewer than one request, or a window that is not a
// whole number of seconds, stops the start.
func (a *App) Throttle(requests int, window time.Duration) Middleware {
	a.mustDeclare("Throttle")

	if requests < 1 || window < time.Second || window%time.Second != 0 {
		a.refuse("a throttle allows 1 request or more in whole seconds, not %d in %v", requests, window)

		window = time.Second
	}

	// The number of the Throttle keys its counts in the counter that instances of the API share.
	a.throttles++
	prefix := "throttle." + strconv.Itoa(a.throttles) + "."
	limits := &limiter{
		app: a, requests: requests, window: window, prefix: prefix, counter: counterOr(a.config.RateCounter, prefix),
	}

	return limits.middleware
}

// counterOr is the counter, or one in memory for the keys of this prefix when it is nil. The one of the database is
// bounded for them.
func counterOr(counter RateCounter, prefix string) RateCounter {
	switch counter := counter.(type) {
	case nil:
		return &memoryCounter{prefix: prefix}
	case *DatabaseCounter:
		return &boundedCounter{names: &memoryCounter{prefix: prefix}, shared: counter}
	default:
		return counter
	}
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

// admit counts the request and tells whether it is within the limit. It announces the limit, and answers 429
// beyond the limit or 500 when the counter fails.
func (l *limiter) admit(w http.ResponseWriter, r *http.Request) bool {
	count, err := l.counter.Hit(r.Context(), l.prefix+clientKey(l.app.clientIP(r)), l.window)

	if err != nil {
		return l.refuse(w, r, fmt.Errorf("throttle: %w", err))
	}

	reset := l.reset()
	l.announce(w.Header(), "a="+strconv.Itoa(max(l.requests-count, 0))+";w="+reset)

	if count > l.requests {
		return l.refuse(w, r, problem.New(http.StatusTooManyRequests, "Retry in "+reset+" seconds.").
			WithHeader("Retry-After", reset))
	}

	return true
}

// announce lists the limit, "60-per-60s";q=60;w=60, and what is left of it until the end of its window,
// "60-per-60s";a=59;w=42, beside those of the throttles around this one (draft-ietf-httpapi-ratelimit-headers-12). The
// same policy is listed once, as the innermost throttle counts it.
func (l *limiter) announce(header http.Header, left string) {
	requests, seconds := strconv.Itoa(l.requests), strconv.Itoa(int(l.window/time.Second))
	name := `"` + requests + "-per-" + seconds + `s"`
	policy, limit := name+";q="+requests+";w="+seconds, name+";"+left

	if i := slices.Index(header.Values("RateLimit-Policy"), policy); i >= 0 {
		header.Values("RateLimit")[i] = limit

		return
	}

	header.Add("RateLimit-Policy", policy)
	header.Add("RateLimit", limit)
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
	_, hits := c.count(key, window)

	return hits, nil
}

// count adds a request of the key, and returns the name that it is counted under, with the requests of that name.
func (c *memoryCounter) count(key string, window time.Duration) (string, int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.startWindow(time.Now().UnixNano() / int64(window))
	counts, key := c.place(key)
	counts[key]++

	return key, counts[key]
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
	if network := c.prefix + networkOf(strings.TrimPrefix(key, c.prefix)); hasRoom(c.networks, network) {
		return network
	}

	return c.prefix + overflowKey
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

// clientKey is the key of the client in the counter: its IP address. An IPv6 client is counted by its /64 network,
// the smallest block a provider hands out, so that it cannot get a new counter by changing its address.
func clientKey(address netip.Addr) string {
	if address.Is6() {
		network, _ := address.Prefix(64)

		return network.String()
	}

	return address.String()
}
