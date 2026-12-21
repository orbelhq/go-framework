package orbel

import (
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/problem"
)

// ServeHTTP answers a request with an X-Request-Id: the entry points of the framework, such as GET /health, then
// the middlewares and the route that matches the path and the method.
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r = withRequestID(w, r)
	setDefaultHeaders(w.Header(), r)
	defer a.recoverPanic(w, r)
	a.access.ServeHTTP(w, r)
}

// panicError is a panic of a handler: its value reaches the client in debug, its stack only the log.
type panicError struct {
	value any
	stack []byte
}

func (e *panicError) Error() string {
	return fmt.Sprintf("panic: %v", e.value)
}

// recoverPanic answers a panic of a handler with a 500 problem, logged with its stack like any internal error.
// http.ErrAbortHandler still aborts the connection.
func (a *App) recoverPanic(w http.ResponseWriter, r *http.Request) {
	value := recover()

	if value == nil {
		return
	}

	// An abort, even wrapped, goes on to net/http, which stops the connection.
	if err, ok := value.(error); ok && errors.Is(err, http.ErrAbortHandler) {
		panic(value)
	}

	a.writeError(w, r, &panicError{value: value, stack: debug.Stack()})
}

// builtins are the entry points of the framework by path, answered to GET and HEAD before the middlewares and the
// routes: /health, and in debug /openapi.json and the /docs page with its files.
func (a *App) builtins() map[string]http.HandlerFunc {
	entries := map[string]http.HandlerFunc{"/health": a.serveHealth}

	if a.config.Debug {
		entries["/openapi.json"] = a.serveOpenAPI

		for path := range docsAssets {
			entries[path] = a.serveDocs
		}
	}

	return entries
}

func (a *App) dispatch(w http.ResponseWriter, r *http.Request) {
	if entry, ok := a.entries[r.URL.Path]; ok && isReadMethod(r.Method) {
		entry(w, r)

		return
	}

	a.routesHandler().ServeHTTP(w, r)
}

// serveHealth answers GET /health, for a load balancer or an orchestrator.
func (a *App) serveHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a.writeJSON(w, r, http.StatusOK, map[string]any{"data": map[string]string{"status": "ok"}})
}

// serveRoute answers with the route that matches the path and the method; else OPTIONS on a known path answers 204
// with Allow, another method 405, and an unknown path 404.
func (a *App) serveRoute(w http.ResponseWriter, r *http.Request) {
	if a.serveMCP(w, r) {
		return
	}

	path := resolveVersion(r)
	route, parts, allow := a.match(r.Method, path)

	switch {
	case route != nil:
		route.setPathValues(r, parts)
		route.served(a).ServeHTTP(w, r)
	case len(allow) == 0:
		a.writeError(w, r, problem.Newf(http.StatusNotFound, "No route matches %q.", path))
	case r.Method == http.MethodOptions:
		w.Header().Set("Allow", strings.Join(allow, ", "))
		w.WriteHeader(http.StatusNoContent)
	default:
		a.writeError(w, r, problem.Newf(http.StatusMethodNotAllowed, "Method %s is not allowed on %q.", r.Method, path).
			WithHeader("Allow", strings.Join(allow, ", ")))
	}
}

// served is the route inside its own middlewares, built once, at its first request: a middleware is called once,
// as the standard func(http.Handler) http.Handler expects, and keeps its state from one request to the next.
func (route *Route) served(a *App) http.Handler {
	route.build.Do(func() {
		route.chain = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := a.serve(w, r, route); err != nil {
				a.writeError(w, r, err)
			}
		})

		for _, middleware := range slices.Backward(route.middlewares) {
			route.chain = middleware(route.chain)
		}
	})

	return route.chain
}

// serve validates the input, calls the handler and writes its result.
func (a *App) serve(w http.ResponseWriter, r *http.Request, route *Route) error {
	a.announceDeprecation(w.Header(), route.Version)

	defer removeFiles(r)

	request, err := a.prepare(w, r, route)
	if err != nil {
		return err
	}

	result, err := route.handler(request)
	if err != nil {
		return err
	}

	return writeResult(w, r, result)
}
