package orbel

import (
	"net/http"
	"slices"
)

// exposedHeaders are the response headers a browser script may read.
const exposedHeaders = "Location, ETag, Deprecation, Sunset, Retry-After, " +
	"RateLimit-Limit, RateLimit-Remaining, RateLimit-Reset, X-Request-Id"

// corsMaxAge is how long, in seconds, a browser keeps the answer to a preflight request.
const corsMaxAge = "600"

// CORS lets browsers call the API from other origins: app.Use(orbel.CORS("https://app.example.com")). With no
// origin, any origin is allowed. It answers preflight requests itself and adds the CORS headers to every other
// response, errors included. With a list of origins, every response names Origin in Vary, the refused ones too, so
// that a shared cache never gives the answer of one origin to another.
func CORS(origins ...string) Middleware {
	if len(origins) == 0 {
		origins = []string{"*"}
	}

	return newCORS(origins, false).middleware
}

// CORSWithCredentials is CORS for the listed origins, which may also send the session cookie (SESSION_COOKIE=true):
// a browser sends it to another origin only with Access-Control-Allow-Credentials: true. It panics on "*", which
// would let any site act with the cookie of the user: name each origin.
func CORSWithCredentials(origin string, more ...string) Middleware {
	origins := append([]string{origin}, more...)

	if slices.Contains(origins, "*") {
		panic(`orbel: CORSWithCredentials takes the origins that may send the cookie, never "*"`)
	}

	return newCORS(origins, true).middleware
}

// corsPolicy is the CORS of a list of origins, read once when the middleware is built.
type corsPolicy struct {
	anyOrigin   bool
	origins     map[string]struct{}
	credentials bool
}

func newCORS(origins []string, credentials bool) corsPolicy {
	policy := corsPolicy{
		anyOrigin: slices.Contains(origins, "*"), origins: map[string]struct{}{}, credentials: credentials,
	}

	for _, origin := range origins {
		policy.origins[origin] = struct{}{}
	}

	return policy
}

func (p corsPolicy) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.serve(w, r, next)
	})
}

// serve answers a preflight of an allowed origin, and adds the CORS headers to any other request it passes on.
func (p corsPolicy) serve(w http.ResponseWriter, r *http.Request, next http.Handler) {
	preflight := isPreflight(r)
	p.vary(w.Header(), preflight)
	allowed := p.allow(w.Header(), r.Header.Get("Origin"))

	if allowed && preflight {
		answerPreflight(w, r)

		return
	}

	exposeHeaders(w.Header(), allowed)
	next.ServeHTTP(w, r)
}

// isPreflight tells whether the request is a CORS preflight: OPTIONS with Access-Control-Request-Method.
func isPreflight(r *http.Request) bool {
	return r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != ""
}

// allow sets the headers that allow the origin, and tells whether it is allowed.
func (p corsPolicy) allow(header http.Header, origin string) bool {
	allowed := p.match(origin)
	if allowed == "" {
		return false
	}

	header.Set("Access-Control-Allow-Origin", allowed)

	if p.credentials {
		header.Set("Access-Control-Allow-Credentials", "true")
	}

	return true
}

// exposeHeaders names the headers that a script of an allowed origin may read.
func exposeHeaders(header http.Header, allowed bool) {
	if allowed {
		header.Set("Access-Control-Expose-Headers", exposedHeaders)
	}
}

// vary names the request headers the response depends on: Origin, with a list of origins, and the headers that a
// preflight request echoes.
func (p corsPolicy) vary(header http.Header, preflight bool) {
	if !p.anyOrigin {
		header.Add("Vary", "Origin")
	}

	if preflight {
		header.Add("Vary", "Access-Control-Request-Method, Access-Control-Request-Headers")
	}
}

// match is the value of Access-Control-Allow-Origin for the Origin of the request, or "" when it is not allowed.
func (p corsPolicy) match(origin string) string {
	if !p.allows(origin) {
		return ""
	}

	if p.anyOrigin {
		return "*"
	}

	return origin
}

// allows tells whether the policy allows the origin: any origin, or one of its list; never a request without one.
func (p corsPolicy) allows(origin string) bool {
	_, listed := p.origins[origin]

	return origin != "" && (p.anyOrigin || listed)
}

func answerPreflight(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Methods", r.Header.Get("Access-Control-Request-Method"))
	w.Header().Set("Access-Control-Max-Age", corsMaxAge)

	if headers := r.Header.Get("Access-Control-Request-Headers"); headers != "" {
		w.Header().Set("Access-Control-Allow-Headers", headers)
	}

	w.WriteHeader(http.StatusNoContent)
}
