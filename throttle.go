package orbel

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/orbelhq/go-framework/cache"
	"github.com/orbelhq/go-framework/problem"
)

// Throttle limits each client, by IP address, to a number of requests per window, counted in the cache:
// app.Use(orbel.Throttle(app.Cache, 60, time.Minute)). Beyond it, the API answers 429 with Retry-After. Every
// response carries the RateLimit-Limit, RateLimit-Remaining and RateLimit-Reset headers.
func Throttle(store *cache.Cache, requests int, window time.Duration) Middleware {
	seconds := max(int64(window.Seconds()), 1)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			now := time.Now().Unix()
			current := now / seconds
			key := fmt.Sprintf("throttle.%d.%d.%s.%d", requests, seconds, client(r), current)
			count := 0

			if _, err := store.Get(key, &count); err != nil {
				count = 0
			}

			count++
			_ = store.Set(key, count, time.Duration(seconds)*time.Second)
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
