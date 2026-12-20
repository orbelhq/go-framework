package orbel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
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

// Throttle limits each client, by IP address, to a number of requests per window, counted in the cache:
// app.Use(orbel.Throttle(app.Cache, 60, time.Minute)). Beyond it, the API answers 429 with Retry-After. Every
// response carries the RateLimit-Limit, RateLimit-Remaining and RateLimit-Reset headers. Each client has one cache
// entry, which expires with its window.
func Throttle(store *cache.Cache, requests int, window time.Duration) Middleware {
	seconds := max(int64(window.Seconds()), 1)
	var lock sync.Mutex

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			now := time.Now().Unix()
			current := now / seconds
			key := fmt.Sprintf("throttle.%d.%d.%s", requests, seconds, client(r))

			lock.Lock()
			count := countHit(r.Context(), store, key, current, seconds)
			lock.Unlock()

			reset := strconv.FormatInt((current+1)*seconds-now, 10)
			w.Header().Set("RateLimit-Limit", strconv.Itoa(requests))
			w.Header().Set("RateLimit-Remaining", strconv.Itoa(max(requests-count, 0)))
			w.Header().Set("RateLimit-Reset", reset)

			if count > requests {
				tooMany(w, reset)

				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// countHit adds the request to the hits of the client in the current window and returns them. The caller holds the
// lock, so that concurrent requests cannot read the same count.
func countHit(ctx context.Context, store *cache.Cache, key string, current, seconds int64) int {
	var stored hits

	if found, err := store.Get(ctx, key, &stored); !found || err != nil || stored.Window != current {
		stored = hits{Window: current}
	}

	stored.Count++
	_ = store.Set(ctx, key, stored, time.Duration(seconds)*time.Second)

	return stored.Count
}

func tooMany(w http.ResponseWriter, reset string) {
	w.Header().Set("Retry-After", reset)
	writeJSON(w, http.StatusTooManyRequests, "application/problem+json",
		problem.New(http.StatusTooManyRequests, "Retry in "+reset+" seconds.").Body())
}

// client is a hash of the IP address of the request, so that no address is written in the cache.
func client(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)

	if err != nil {
		host = r.RemoteAddr
	}

	sum := sha256.Sum256([]byte(host))

	return hex.EncodeToString(sum[:])
}
