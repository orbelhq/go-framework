package orbel

import (
	"errors"
	"fmt"
	"maps"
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
	if isAbort(value) {
		panic(value)
	}

	a.writeError(w, r, &panicError{value: value, stack: debug.Stack()})
}

// isAbort tells whether a panic is http.ErrAbortHandler, even wrapped.
func isAbort(value any) bool {
	err, ok := value.(error)

	return ok && errors.Is(err, http.ErrAbortHandler)
}

// healthPath is the path of the health check.
const healthPath = "/health"

// builtins are the entry points of the framework by path, answered to GET and HEAD before the middlewares and the
// routes: /health, and in debug /openapi.json and the /docs page with its files.
func (a *App) builtins() map[string]http.HandlerFunc {
	entries := map[string]http.HandlerFunc{healthPath: a.serveHealth}

	if a.config.Debug {
		maps.Copy(entries, a.debugEntries())
	}

	return entries
}

// debugEntries are /openapi.json and the /docs page with its files.
func (a *App) debugEntries() map[string]http.HandlerFunc {
	entries := map[string]http.HandlerFunc{"/openapi.json": a.serveOpenAPI}

	for path := range docsAssets {
		entries[path] = a.serveDocs
	}

	return entries
}

// dispatch answers a request to a host of the API, and refuses another one.
func (a *App) dispatch(w http.ResponseWriter, r *http.Request) {
	if a.refusesHost(r) {
		a.serveMisdirected(w, r)

		return
	}

	a.serveHosted(w, r)
}

// serveHosted gives the request to an entry point of the framework, or to the routes.
func (a *App) serveHosted(w http.ResponseWriter, r *http.Request) {
	if entry, ok := a.entries[r.URL.Path]; ok && isReadMethod(r.Method) {
		entry(w, r)

		return
	}

	a.routesHandler().ServeHTTP(w, a.canonical(r))
}

// serveHealth answers GET /health, for a load balancer or an orchestrator.
func (a *App) serveHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a.writeJSON(w, r, http.StatusOK, map[string]any{"data": map[string]string{"status": "ok"}})
}

// serveRoute answers with the route that matches the path and the method; else OPTIONS on a known path answers 204
// with Allow, another method 405, and an unknown path 404.
func (a *App) serveRoute(w http.ResponseWriter, r *http.Request) {
	if !a.serveMCP(w, r) {
		a.serveMatched(w, r)
	}
}

// serveMatched serves the route that matches the path and the method of the request.
func (a *App) serveMatched(w http.ResponseWriter, r *http.Request) {
	route, parts, allow := a.match(r.Method, r.URL.Path)
	if route == nil {
		a.answerUnmatched(w, r, allow)

		return
	}

	route.setPathValues(r, parts)
	route.chain().ServeHTTP(w, r)
}

// answerUnmatched answers a request that no route matches: 404 on an unknown path, 204 with Allow to OPTIONS on a
// known one, 405 with Allow to another method.
func (a *App) answerUnmatched(w http.ResponseWriter, r *http.Request, allow []string) {
	if len(allow) == 0 {
		a.writeError(w, r, problem.New(http.StatusNotFound, fmt.Sprintf("No route matches %q.", r.URL.Path)))

		return
	}

	if r.Method == http.MethodOptions {
		w.Header().Set("Allow", strings.Join(allow, ", "))
		w.WriteHeader(http.StatusNoContent)

		return
	}

	a.writeError(w, r, methodNotAllowed(r.Method, r.URL.Path, allow))
}

// methodNotAllowed is the 405 of a method that no route of the path takes, with the methods it takes in Allow.
func methodNotAllowed(method, path string, allow []string) *problem.Error {
	detail := fmt.Sprintf("Method %s is not allowed on %q.", method, path)

	return problem.New(http.StatusMethodNotAllowed, detail).WithHeader("Allow", strings.Join(allow, ", "))
}

// wrap builds the route inside its own middlewares. Route.chain calls it once, at the first request of the route: a
// middleware is called once, as the standard func(http.Handler) http.Handler expects, and keeps its state from one
// request to the next. One that panics then panics again at each request, which answers 500: no request skips a
// middleware.
func (route *Route) wrap() http.Handler {
	var chain http.Handler = http.HandlerFunc(route.serveHTTP)

	for _, middleware := range slices.Backward(route.middlewares) {
		chain = middleware(chain)
	}

	return chain
}

// serveHTTP serves the request with the handler of the route, inside its middlewares.
func (route *Route) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if err := route.app.serve(w, r, route); err != nil {
		route.app.writeError(w, r, err)
	}
}

// serve validates the input, calls the handler and writes its result.
func (a *App) serve(w http.ResponseWriter, r *http.Request, route *Route) error {
	a.announceDeprecation(w.Header(), route.Version)

	defer removeFiles(r)

	request, err := a.prepare(w, r, route)
	if err != nil {
		return err
	}

	return respond(w, request)
}

// respond calls the handler of the route, alone among the conditional writes of its resource, and writes its result.
func respond(w http.ResponseWriter, request *Request) error {
	result, err := call(request)
	if err != nil {
		return err
	}

	return writeResult(w, request.Request, result)
}

// call calls the handler of the route; a conditional write holds the lock of its resource for the whole call.
func call(request *Request) (any, error) {
	release, err := request.route.app.holdResource(request)
	if err != nil {
		return nil, err
	}

	defer release()

	return request.route.handler(request)
}
