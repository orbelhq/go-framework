package orbel

import (
	"maps"
	"net/http"
	"reflect"
	"runtime"
	"slices"
	"strings"
)

// Routes are the routes and the groups of a domain, which app.Version mounts:
//
//	func Routes(app *orbel.App) orbel.Routes {
//		users := NewHandler(NewService(app.Storage()))
//
//		return orbel.Routes{
//			orbel.Get("/users", users.List).Summary("List the users"),
//			orbel.Post("/users", users.Create).Summary("Create a user"),
//			orbel.Group("/users/{id:int}").RequireSession().Routes(
//				orbel.Delete("", users.Delete).Summary("Delete a user"),
//			),
//		}
//	}
type Routes []Endpoint

// Endpoint is an entry of Routes: a *Route or a *RouteGroup.
type Endpoint interface {
	mount(at scope) []*Route
}

// scope is where routes are mounted: what the version and the groups around them give them.
type scope struct {
	version         int
	prefix          string
	middlewares     []Middleware
	requiresSession bool
}

// HandlerFunc answers a route: it gets the checked input In, and returns Out, which goes in {"data": ...}, or an error.
//
// In is a struct whose tags say where each field comes from, path:"id", query:"name" or json:"email", with its rules in
// a validate tag; None takes no input. Out gives the status and the schema of the answer: 200 for a value or a
// store.Page[T], 201 for a Created[T], 204 for None; a Response[T] chooses its status and its headers.
type HandlerFunc[In, Out any] func(r *Request, in In) (Out, error)

// Route is one method and path of the API, and the handler that answers it. Get, Post and the others make one. Its
// methods say what the types of its handler cannot say. app.Version and app.Routes mount a copy of it.
//
// Every method that returns a *Route, such as Summary or Use, changes this route in place and returns the same pointer,
// for the next call. In 3.0 a route becomes an immutable value, and they return a changed copy: keep what they return.
type Route struct {
	Method string
	// Path is the path as it is written, "/users/{id:int}"; with its version and its groups in App.Endpoints.
	Path string
	// Version is the version of the API that mounts the route, 0 without one.
	Version int

	summary string
	maxBody int64
	isTool  bool
	// isIdempotent tells whether a request that its client sends again gets the first answer.
	isIdempotent bool
	caching      caching
	// raw is the handler of App.Handle, which writes its answer itself: it has neither input nor output.
	raw http.Handler
	// isBounded tells whether the context of a raw handler ends at the deadline of a request.
	isBounded bool
	// precondition is what the route does of If-Match, and headers what it says of the headers of its success.
	precondition precondition
	headers      map[string]string
	guards       scope
	handler      func(r *Request, input reflect.Value) (reply, error)
	name         string
	input        input
	output       output
	segments     []segment
	chain        http.Handler
}

// Get is a GET route: orbel.Get("/users/{id:int}", users.Show). It answers HEAD too.
//
// A parameter of the path is a text, {name}, an integer from 0, {id:int}, or a UUID, {key:uuid}.
func Get[In, Out any](path string, handler HandlerFunc[In, Out]) *Route {
	return newRoute(http.MethodGet, path, handler)
}

// Post is a POST route; a handler that creates a resource returns a Created.
func Post[In, Out any](path string, handler HandlerFunc[In, Out]) *Route {
	return newRoute(http.MethodPost, path, handler)
}

// Put is a PUT route.
func Put[In, Out any](path string, handler HandlerFunc[In, Out]) *Route {
	return newRoute(http.MethodPut, path, handler)
}

// Patch is a PATCH route.
func Patch[In, Out any](path string, handler HandlerFunc[In, Out]) *Route {
	return newRoute(http.MethodPatch, path, handler)
}

// Delete is a DELETE route.
func Delete[In, Out any](path string, handler HandlerFunc[In, Out]) *Route {
	return newRoute(http.MethodDelete, path, handler)
}

// newRoute reads the types of the handler once; App.Version reports what is wrong with them.
func newRoute[In, Out any](method, path string, handler HandlerFunc[In, Out]) *Route {
	return &Route{
		Method: method, Path: path, name: nameOf(handler),
		input: inputOf(reflect.TypeFor[In]()), output: outputOf(reflect.TypeFor[Out]()),
		handler: func(r *Request, input reflect.Value) (reply, error) {
			in, _ := reflect.TypeAssert[In](input)

			out, err := handler(r, in)
			if err != nil {
				return reply{}, err
			}

			return replyOf(r, out), nil
		},
	}
}

// nameOf is the name of a handler without its package path: users.Handler.Show.
func nameOf(handler any) string {
	name := runtime.FuncForPC(reflect.ValueOf(handler).Pointer()).Name()
	name = strings.TrimSuffix(name[strings.LastIndex(name, "/")+1:], "-fm")

	return strings.NewReplacer("(*", "", ")", "").Replace(name)
}

// String is the route as orbel routes writes it: GET /v1/users/{id:int}.
func (route *Route) String() string {
	return route.Method + " " + route.Path
}

// Summary describes the route in one line, for the documentation, orbel routes and the agents.
func (route *Route) Summary(summary string) *Route {
	route.summary = summary

	return route
}

// Use adds middlewares around this route only, inside those of the application and of its groups, the first one
// outermost: orbel.Post("/sessions", sessions.Create).Use(app.Throttle(5, time.Minute)).
func (route *Route) Use(middlewares ...Middleware) *Route {
	route.guards.middlewares = append(route.guards.middlewares, middlewares...)

	return route
}

// RequireSession lets a request reach the handler only with a valid session, otherwise 401. The handler reads it with
// r.Session().
func (route *Route) RequireSession() *Route {
	route.guards.requiresSession = true

	return route
}

// MaxBody takes a body of up to this number of bytes: MaxBody(1 << 20) for 1 MiB. It is 128 KiB by default, and 10 MB
// for a form with files.
func (route *Route) MaxBody(bytes int64) *Route {
	route.maxBody = bytes

	return route
}

// MCP makes the route a tool of POST /mcp too, for AI agents. A call runs the same checks as a request: the session,
// the middlewares of the route and of its groups, the validation. The middlewares of the application run once, around
// the message: guard a part of the API with a group, not with a middleware that reads the path.
func (route *Route) MCP() *Route {
	route.isTool = true

	return route
}

// Precondition gives If-Match to the handler, which checks it with orbel.Precondition or orbel.VersionPrecondition: one
// that forgets it answers 500. A write that does not say so answers 412: the client would believe that it was checked.
func (route *Route) Precondition() *Route {
	route.precondition = checked

	return route
}

// RequirePrecondition is Precondition, and answers 428 to a request without If-Match (RFC 6585 §3): no client writes
// over a change that it has not seen.
func (route *Route) RequirePrecondition() *Route {
	route.precondition = required

	return route
}

// Header describes a header of the success in the OpenAPI document, where those of Orbel, such as ETag, already are:
// Header("X-Total-Count", "The number of entries.").
func (route *Route) Header(name, description string) *Route {
	route.headers = maps.Clone(route.headers)
	if route.headers == nil {
		route.headers = map[string]string{}
	}

	route.headers[name] = description

	return route
}

// mount is a copy of the route at its place in the API, so that two versions can hold the same routes.
func (route *Route) mount(at scope) []*Route {
	mounted := *route
	mounted.Path, mounted.Version = at.prefix+route.Path, at.version
	mounted.guards = at.around(route.guards)

	return []*Route{&mounted}
}

// around is the scope inside this one: its prefix after, its middlewares inside.
func (at scope) around(inner scope) scope {
	return scope{
		version: at.version, prefix: at.prefix + inner.prefix,
		middlewares:     slices.Concat(at.middlewares, inner.middlewares),
		requiresSession: at.requiresSession || inner.requiresSession,
	}
}

// RouteGroup is a prefix and its guards around a list of routes, written once so that no route inside can miss them.
type RouteGroup struct {
	guards scope
	routes Routes
}

// Group starts a group of routes under a prefix:
//
//	orbel.Group("/admin").RequireSession().Use(adminOnly).Routes(
//		orbel.Get("/stats", stats.Show), // GET /v1/admin/stats
//	)
func Group(prefix string) *RouteGroup {
	return &RouteGroup{guards: scope{prefix: prefix}}
}

// Use adds middlewares around the routes of the group, the first one outermost.
func (g *RouteGroup) Use(middlewares ...Middleware) *RouteGroup {
	g.guards.middlewares = append(g.guards.middlewares, middlewares...)

	return g
}

// RequireSession lets a request reach the handlers of the group only with a valid session, otherwise 401.
func (g *RouteGroup) RequireSession() *RouteGroup {
	g.guards.requiresSession = true

	return g
}

// Routes gives the group its routes and its groups.
func (g *RouteGroup) Routes(routes ...Endpoint) *RouteGroup {
	g.routes = routes

	return g
}

// mount mounts the routes of the group inside its prefix and its guards.
func (g *RouteGroup) mount(at scope) []*Route {
	return g.routes.mount(at.around(g.guards))
}

// mount mounts each entry in order.
func (r Routes) mount(at scope) []*Route {
	var mounted []*Route

	for _, endpoint := range r {
		mounted = append(mounted, endpoint.mount(at)...)
	}

	return mounted
}

// Description tells what a route does, for orbel routes.
type Description struct {
	// Summary is the line given to Route.Summary.
	Summary string
	// Handler is the name of the function that answers, such as users.Handler.Show.
	Handler string
	// IsTool tells whether the route is a tool of POST /mcp.
	IsTool bool
	// Input is the JSON Schema of what the route takes: its path, its query and its body.
	Input map[string]any
}

// Describe tells what the route does, for orbel routes.
func (route *Route) Describe() Description {
	return Description{
		Summary: route.summary, Handler: route.name, IsTool: route.isTool, Input: route.argumentsSchema(),
	}
}
