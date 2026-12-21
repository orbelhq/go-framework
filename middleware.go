package orbel

import (
	"net/http"
	"slices"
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
