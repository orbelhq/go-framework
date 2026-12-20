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

	"github.com/orbelhq/go-framework/cache"
	"github.com/orbelhq/go-framework/problem"
)

// hits is what the cache holds for a client: its number of requests in the current window.
type hits struct {
	Window int64 `json:"window"`
	Count  int   `json:"count"`
}

// Throttle limits each client, by IP address, to a number of requests per window, counted in the cache of the app:
// app.Use(app.Throttle(60, time.Minute)). Behind a load balancer, TRUSTED_PROXIES names it, so that each client is
// counted by its own address from X-Forwarded-For; an IPv6 client is counted by its /64 network. Beyond the limit,
// the API answers 429 with Retry-After. Every response carries the RateLimit-Limit, RateLimit-Remaining and
// RateLimit-Reset headers. Each client has one cache entry, which expires with its window. When the cache fails, the
// request answers 500 and the error is logged.
func (a *App) Throttle(requests int, window time.Duration) Middleware {
	seconds := max(int64(window.Seconds()), 1)
	counter := &hitCounter{cache: a.Cache}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			now := time.Now().Unix()
			current := now / seconds
			key := fmt.Sprintf("throttle.%d.%d.%s", requests, seconds, client(a.clientIP(r)))

			count, err := counter.add(r.Context(), key, current, seconds)

			if err != nil {
				a.writeError(w, r, fmt.Errorf("throttle: %w", err))

				return
			}

			reset := strconv.FormatInt((current+1)*seconds-now, 10)
			setRateLimit(w.Header(), requests, count, reset)

			if count > requests {
				tooMany(w, r, reset)

				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// hitCounter counts the hits of the clients in the cache, under a lock, so that concurrent requests of a process
// cannot read the same count.
type hitCounter struct {
	cache *cache.Cache
	lock  sync.Mutex
}

// add adds the request to the hits of the client in the current window and returns them.
func (c *hitCounter) add(ctx context.Context, key string, current, seconds int64) (int, error) {
	c.lock.Lock()
	defer c.lock.Unlock()

	var stored hits

	found, err := c.cache.Get(ctx, key, &stored)

	if err != nil {
		return 0, err
	}

	if !found || stored.Window != current {
		stored = hits{Window: current}
	}

	stored.Count++

	return stored.Count, c.cache.Set(ctx, key, stored, time.Duration(seconds)*time.Second)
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
