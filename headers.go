package orbel

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// setDefaultHeaders sets the headers every response starts with; a middleware or a handler that sets one of them
// replaces it. Cache-Control follows RFC 9111: a client may keep a response but checks its ETag before it uses it,
// and a shared cache never keeps the response to a signed-in request. Vary names Accept-Version on a path that has
// no /v{n} prefix, as that header chooses the version.
func setDefaultHeaders(header http.Header, r *http.Request) {
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Cache-Control", cacheControl(r))

	if !versionPrefix.MatchString(r.URL.Path) {
		header.Add("Vary", "Accept-Version")
	}
}

func cacheControl(r *http.Request) string {
	if r.Header.Get("Authorization") != "" || hasCookie(r, SessionCookieName) {
		return "private, no-cache"
	}

	return "no-cache"
}

// hasCookie tells whether the request sends the cookie.
func hasCookie(r *http.Request, name string) bool {
	_, err := r.Cookie(name)

	return err == nil
}

// listedHeaders are the headers whose values the response adds to those that the API set (RFC 9110 §5.3).
var listedHeaders = []string{"Vary", "Set-Cookie", "Access-Control-Expose-Headers", "Link"}

// canonicalHeader is the header with the canonical name of each field: the values of set-cookie and Set-Cookie
// are those of Set-Cookie.
func canonicalHeader(header http.Header) http.Header {
	if len(header) == 0 {
		return nil
	}

	canonical := make(http.Header, len(header))

	for name, values := range header {
		key := http.CanonicalHeaderKey(name)
		canonical[key] = append(canonical[key], values...)
	}

	return canonical
}

func addHeader(header http.Header, key string, values []string) {
	if len(values) == 0 {
		return
	}

	if slices.Contains(listedHeaders, key) {
		header[key] = append(header[key], values...)

		return
	}

	header[key] = values
}

// mergeHeaders adds the headers of a response, own, to those that the API or a middleware set: see Response.Header.
func mergeHeaders(header, own http.Header) {
	own = canonicalHeader(own)
	restrictions := cacheRestrictions(header, own)

	for key, values := range own {
		addHeader(header, key, values)
	}

	restrictCaches(header, restrictions)
}

// cacheRestrictions are the directives of Cache-Control that keep a response out of caches, no-store and private,
// that the API or a middleware set and that the Cache-Control of the response, own, would drop.
func cacheRestrictions(header, own http.Header) []string {
	if len(own["Cache-Control"]) == 0 {
		return nil
	}

	lines := header.Values("Cache-Control")

	return slices.DeleteFunc([]string{"no-store", "private"}, func(name string) bool { return !mentions(lines, name) })
}

// restrictCaches keeps a response that sets a cookie out of every cache, and gives the Cache-Control of the response
// the restrictions that it misses, as lines before its own.
func restrictCaches(header http.Header, restrictions []string) {
	if len(header["Set-Cookie"]) > 0 {
		header.Set("Cache-Control", "no-store")

		return
	}

	if len(restrictions) == 0 {
		return
	}

	lines := header.Values("Cache-Control")
	header["Cache-Control"] = append(missingDirectives(lines, restrictions), lines...)
}

// missingDirectives are the restrictions that the lines of Cache-Control do not hold. A quoted argument, as in
// no-cache="a,private", may hold a comma (RFC 9110 §5.6.4): lines with a quote miss them all, which only repeats one.
func missingDirectives(lines, restrictions []string) []string {
	if slices.ContainsFunc(lines, func(line string) bool { return strings.Contains(line, `"`) }) {
		return restrictions
	}

	return slices.DeleteFunc(restrictions, func(name string) bool { return mentions(lines, name) })
}

// mentions tells whether a directive of the lines of Cache-Control, split at each comma, is the directive without
// an argument, whatever its case: private="X-A" restricts a field only (RFC 9111 §5.2.2.7).
func mentions(lines []string, name string) bool {
	return slices.ContainsFunc(strings.Split(strings.Join(lines, ","), ","), func(directive string) bool {
		return strings.EqualFold(strings.TrimSpace(directive), name)
	})
}

// caching is how long a client may use an answer without asking again, when the route says so.
type caching struct {
	isSet  bool
	maxAge time.Duration
}

// Cache lets a client, and the caches between, use the answer of a GET for a while without asking again:
//
//	orbel.Get("/countries", countries.List).Cache(time.Hour) // Cache-Control: max-age=3600
//
// It holds for a 200, and the answer to a request that sends Authorization or the session cookie stays private. A
// middleware that signs clients in another way sets Cache-Control: private or no-store itself, which is kept. Without
// Cache, a client keeps the answer but asks each time whether its ETag is still the same.
func (route Route) Cache(maxAge time.Duration) Route {
	route.caching = caching{isSet: true, maxAge: maxAge}

	return route
}

// checkCaching refuses a time that Cache-Control cannot say.
func (route *mountedRoute) checkCaching() error {
	if !route.caching.isSet {
		return nil
	}

	if route.Method != http.MethodGet {
		return errors.New("only the answer of a GET is kept with Cache")
	}

	if route.caching.maxAge < time.Second {
		return errors.New("Cache keeps an answer for 1 second or more")
	}

	return nil
}

// cached is the header of a successful answer of the route, with its Cache-Control unless the handler gave one.
func (route *mountedRoute) cached(answer reply) http.Header {
	header := canonicalHeader(answer.header)
	if !route.caching.isSet || answer.status != http.StatusOK || header.Get("Cache-Control") != "" {
		return answer.header
	}

	if header == nil {
		header = http.Header{}
	}

	header.Set("Cache-Control", "max-age="+strconv.FormatInt(int64(route.caching.maxAge/time.Second), 10))

	return header
}
