package orbel

import (
	"net/http"
	"slices"
)

// Middleware wraps the handler of every route, the standard way: func(next http.Handler) http.Handler.
type Middleware func(next http.Handler) http.Handler

// Use adds middlewares around the routes, the first one outermost. They also see the 404, 405 and OPTIONS
// answers, but not GET /health. Each middleware is called once, when the API serves its first request; Use panics
// after that, as a middleware added then would never run. The middlewares run again for each tool call of POST /mcp,
// with the path of the tool, in the context of the /mcp request: one that must act once per client request marks
// that context, as Throttle does.
func (a *App) Use(middlewares ...Middleware) {
	a.mustDeclare("app.Use is called")
	a.middlewares = append(a.middlewares, middlewares...)
}

// mustDeclare panics once the API served its first request: a middleware added then would never run, and a route
// declared then would change the routes while requests read them.
func (a *App) mustDeclare(what string) {
	if a.chainBuilt.Load() {
		panic("orbel: " + what + " after the API served its first request")
	}
}

// wrapRoutes builds the router inside the middlewares of app.Use. It closes the declarations even when a middleware
// panics, so that one added after a failed build panics instead of never running.
func (a *App) wrapRoutes() http.Handler {
	defer a.chainBuilt.Store(true)

	var chain http.Handler = http.HandlerFunc(a.serveRoute)

	for _, middleware := range slices.Backward(a.middlewares) {
		chain = middleware(chain)
	}

	return chain
}
