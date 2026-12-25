package orbel

import (
	"cmp"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/v3/problem"
	"github.com/orbelhq/go-framework/v3/store"
)

// Middleware wraps the handler of every route, the standard way: func(next http.Handler) http.Handler.
type Middleware func(next http.Handler) http.Handler

// wrap is the handler inside the middlewares, the first one outermost.
func wrap(handler http.Handler, middlewares []Middleware) http.Handler {
	for _, middleware := range slices.Backward(middlewares) {
		handler = middleware(handler)
	}

	return handler
}

// server answers the requests with what the declaration gave: it is made once the declaration ended, and no request
// changes it.
type server struct {
	app *App
	// access logs each request, then dispatches it.
	access http.Handler
	// entries are the entry points of the framework, by path.
	entries map[string]http.HandlerFunc
	// handler is the routes inside the middlewares of App.Use.
	handler http.Handler
	// bounded is handler under the deadline of a request.
	bounded http.Handler
	tree    *node
	// hasRaw tells whether a route is one of App.Handle.
	hasRaw bool
}

// newServer is the server of an API whose declaration ended.
func newServer(app *App) *server {
	s := &server{app: app, entries: app.builtins(), tree: app.tree}
	s.handler = wrap(http.HandlerFunc(s.serveRoutes), app.middlewares)
	s.bounded = app.bounded(s.handler)
	s.hasRaw = slices.ContainsFunc(app.routes, func(route *mountedRoute) bool { return route.raw != nil })
	s.access = accessLog{logger: app.config.Logger, level: app.config.AccessLogLevel.Level(), next: s.dispatch}

	return s
}

// ServeHTTP answers a request with an X-Request-Id: the entry points of the framework, such as GET /health, then
// the middlewares and the route that matches the path and the method.
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.server.ServeHTTP(w, r)
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r = withRequestID(w, r)
	setDefaultHeaders(w.Header(), r)
	defer s.app.recoverPanic(w, r)
	s.access.ServeHTTP(w, r)
}

// builtins are the entry points of the framework by path, answered to GET and HEAD before the middlewares and the
// routes: the probes, and in debug /openapi.json and the /docs page with its files.
func (a *App) builtins() map[string]http.HandlerFunc {
	entries := a.probes()
	if !a.config.Debug {
		return entries
	}

	entries["/openapi.json"] = a.serveOpenAPI

	for path := range docsAssets {
		entries[path] = a.serveDocs
	}

	return entries
}

// dispatch answers a request to a host of the API, and refuses another one: an entry point of the framework, or else
// the routes inside the middlewares.
func (s *server) dispatch(w http.ResponseWriter, r *http.Request) {
	if s.app.refusesHost(r) {
		s.app.serveMisdirected(w, r)

		return
	}

	if entry, isBuiltin := s.entries[barePath(r)]; isBuiltin && isReadMethod(r.Method) {
		entry(w, r)

		return
	}

	r = s.canonical(r)
	s.handlerOf(r).ServeHTTP(w, r)
}

// barePath is the path of the request, whose slash at the end counts for nothing.
func barePath(r *http.Request) string {
	return strings.TrimSuffix(r.URL.EscapedPath(), "/")
}

// serveRoutes answers with the route of the path and the method. The path comes first: 404 when no route has it, then
// OPTIONS answers 204 with Allow, and a method that no route of the path takes 405.
func (s *server) serveRoutes(w http.ResponseWriter, r *http.Request) {
	if s.app.servesMCP(r.URL.Path) {
		s.app.serveMCP(w, r)

		return
	}

	parts, isPath := splitPath(r.URL.EscapedPath())
	if end := s.tree.find(parts); isPath && end != nil {
		s.serveEnd(w, r, end)

		return
	}

	s.serveMissing(w, r)
}

// serveMissing answers a request that no route takes: 404, or what a method that is not GET gets from an entry point of
// the framework, such as POST /health.
func (s *server) serveMissing(w http.ResponseWriter, r *http.Request) {
	if s.entries[barePath(r)] != nil {
		s.app.refuseMethod(w, r, []string{http.MethodGet, http.MethodHead, http.MethodOptions})

		return
	}

	s.app.writeError(w, r, problem.New(http.StatusNotFound, fmt.Sprintf("No route matches %q.", r.URL.Path)))
}

// serveEnd answers a request whose path ends at the node. A method without a route is told the type that the PATCH of
// the path takes (RFC 5789 §3.1).
func (s *server) serveEnd(w http.ResponseWriter, r *http.Request, end *node) {
	if route := end.route(r.Method); route != nil {
		s.app.versions[route.version].announce(w.Header())
		route.serve(w, r)

		return
	}

	if patch := end.route(http.MethodPatch); patch != nil && patch.raw == nil {
		w.Header().Set("Accept-Patch", patch.mediaTypes())
	}

	s.app.refuseMethod(w, r, end.allow())
}

// refuseMethod answers a method that a path does not take with those that it does: 204 to OPTIONS, 405 to another.
func (a *App) refuseMethod(w http.ResponseWriter, r *http.Request, allowed []string) {
	w.Header().Set("Allow", strings.Join(allowed, ", "))

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)

		return
	}

	a.writeError(w, r, problem.New(http.StatusMethodNotAllowed,
		fmt.Sprintf("Method %s is not allowed on %q.", r.Method, r.URL.Path)))
}

// serve gives the request the parameters of the path, then to the handler inside its middlewares.
func (route *mountedRoute) serve(w http.ResponseWriter, r *http.Request) {
	parts, _ := splitPath(r.URL.EscapedPath())

	for i, segment := range route.segments {
		if segment.name != "" {
			r.SetPathValue(segment.name, parts[i])
		}
	}

	route.chain.ServeHTTP(w, r)
}

// handle is the handler of the route, inside its middlewares.
func (a *App) handle(route *mountedRoute) http.Handler {
	if route.raw != nil {
		return limitedRaw(route)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer removeFiles(r)

		if err := a.answer(w, r, route); err != nil {
			a.writeError(w, r, err)
		}
	})
}

// answer checks the session, then the page and the input of the request, calls the handler and writes its answer.
func (a *App) answer(w http.ResponseWriter, r *http.Request, route *mountedRoute) error {
	request, err := a.requestOf(r, route)
	if err != nil {
		return err
	}

	if route.isIdempotent {
		return a.answerOnce(w, request)
	}

	in, err := route.read(w, r)
	if err != nil {
		return err
	}

	shown, err := a.run(request, in)
	if err == nil {
		shown.write(w, r)
	}

	return err
}

// run calls the handler with its checked input.
func (a *App) run(r *Request, in reflect.Value) (*representation, error) {
	answer, err := r.route.handler(r, in)
	if err := cmp.Or(err, r.checkCompared()); err != nil {
		return nil, err
	}

	answer.header = r.route.cached(answer)
	answer.isResource = a.showsResource(r.Request, r.route, answer)

	return answer.representation()
}

// showsResource tells whether an answer shows what a GET of the resource does, so that its ETag is the one of the next
// GET (RFC 9110 §8.8.3): the 200 of a GET, a creation or a change that answers the type that the GET does, or the 200
// of an action, such as POST /orders/7/pay, that is Versioned. Without a version, its JSON may not be that of the GET.
func (a *App) showsResource(r *http.Request, route *mountedRoute, answer reply) bool {
	if answer.status == http.StatusOK && route.Method == http.MethodPost {
		return namesVersion(answer.body)
	}

	if route.Method == http.MethodGet {
		return answer.status == http.StatusOK
	}

	read := a.server.readOf(answer.path(r))

	return read != nil && read.output.shows(route.output)
}

// readOf is the GET route of a path, nil without one.
func (s *server) readOf(path string) *mountedRoute {
	parts, isPath := splitPath(path)

	end := s.tree.find(parts)
	if !isPath || !strings.HasPrefix(path, "/") || end == nil {
		return nil
	}

	return end.route(http.MethodGet)
}

// requestOf is the request that a handler gets: its session when the route requires one, its page when the route
// answers one.
func (a *App) requestOf(r *http.Request, route *mountedRoute) (*Request, error) {
	request := &Request{Request: r, route: route, page: store.PageRequest{Number: 1, Size: store.DefaultPageSize}}

	var err error

	if route.guards.requiresSession {
		request.session, err = a.session(r)
	}

	if err == nil {
		err = route.refuseIfMatch(r)
	}

	if err == nil && route.output.isPaginated {
		request.page, err = readPage(r)
	}

	return request, err
}
