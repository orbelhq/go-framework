package orbel

import (
	"net/http"
	"slices"
	"strconv"
)

// Middleware wraps the handler of every route, the standard way: func(next http.Handler) http.Handler.
type Middleware func(next http.Handler) http.Handler

// Use adds middlewares around the routes, the first one outermost. They also see the 404, 405 and OPTIONS
// answers, but not GET /health.
func (a *App) Use(middlewares ...Middleware) {
	a.middlewares = append(a.middlewares, middlewares...)
	a.chain = http.HandlerFunc(a.serveRoute)

	for _, middleware := range slices.Backward(a.middlewares) {
		a.chain = middleware(a.chain)
	}
}

// exposedHeaders are the response headers a browser script may read.
const exposedHeaders = "Location, ETag, Deprecation, Sunset, Retry-After, " +
	"RateLimit-Limit, RateLimit-Remaining, RateLimit-Reset, X-Request-Id"

// corsMaxAge is how long, in seconds, a browser keeps the answer to a preflight request.
const corsMaxAge = 600

// CORS lets browsers call the API from other origins: app.Use(orbel.CORS("https://app.example.com")). With no
// origin, any origin is allowed. It answers preflight requests itself and adds the CORS headers to every other
// response, errors included. With a list of origins, every response names Origin in Vary, the refused ones too, so
// that a shared cache never gives the answer of one origin to another.
func CORS(origins ...string) Middleware {
	if len(origins) == 0 {
		origins = []string{"*"}
	}

	return cors(origins, false)
}

// CORSWithCredentials is CORS for the listed origins, which may also send the session cookie (SESSION_COOKIE=true):
// a browser sends it to another origin only with Access-Control-Allow-Credentials: true. It panics on "*", which
// would let any site act with the cookie of the user: name each origin.
func CORSWithCredentials(origin string, more ...string) Middleware {
	origins := append([]string{origin}, more...)

	if slices.Contains(origins, "*") {
		panic(`orbel: CORSWithCredentials takes the origins that may send the cookie, never "*"`)
	}

	return cors(origins, true)
}

func cors(origins []string, credentials bool) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := allowedOrigin(w.Header(), origins, r.Header.Get("Origin"))

			if origin == "" {
				next.ServeHTTP(w, r)

				return
			}

			setOrigin(w.Header(), origin)

			if credentials {
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}

			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				preflight(w, r)

				return
			}

			w.Header().Set("Access-Control-Expose-Headers", exposedHeaders)
			next.ServeHTTP(w, r)
		})
	}
}

func preflight(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Methods", r.Header.Get("Access-Control-Request-Method"))
	w.Header().Set("Access-Control-Max-Age", strconv.Itoa(corsMaxAge))

	if headers := r.Header.Get("Access-Control-Request-Headers"); headers != "" {
		w.Header().Set("Access-Control-Allow-Headers", headers)
	}

	w.WriteHeader(http.StatusNoContent)
}

func setOrigin(header http.Header, origin string) {
	header.Set("Access-Control-Allow-Origin", origin)
}

// allowedOrigin is the value of Access-Control-Allow-Origin, or "" when the request has no allowed origin. With a
// list of origins, the response depends on Origin: Vary names it.
func allowedOrigin(header http.Header, origins []string, origin string) string {
	if !slices.Contains(origins, "*") {
		header.Add("Vary", "Origin")
	}

	switch {
	case origin == "":
		return ""
	case slices.Contains(origins, "*"):
		return "*"
	case slices.Contains(origins, origin):
		return origin
	}

	return ""
}
