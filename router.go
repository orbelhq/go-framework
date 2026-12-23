package orbel

import (
	"fmt"
	"net/http"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/orbelhq/go-framework/internal/validation"
)

// handler answers a route: the typed handler wrapped by declare, which returns what goes in {"data": ...}.
type handler func(r *Request) (any, error)

// Router declares the routes of one version of the API, served under /v{n}.
type Router struct {
	version     int
	app         *App
	prefix      string
	middlewares []Middleware
}

// Route is one method and path of the API, with its handler, summary and input.
type Route struct {
	Method          string
	Path            string
	Version         int
	handler         handler
	function        any
	output          reflect.Type
	success         reflect.Type
	summary         string
	rules           validation.Rules
	maxBody         int64
	input           *binder
	requiresSession bool
	toolName        string
	app             *App
	paginated       bool
	example         any
	segments        []segment
	parameters      []parameter
	middlewares     []Middleware
	chain           func() http.Handler
}

// Group declares routes under a prefix, with the middlewares of the router and those the group adds with Use:
//
//	r.Group("/admin", func(admin *orbel.Router) {
//		admin.Use(adminOnly)
//		orbel.Get(admin, "/stats", stats.Show) // GET /v1/admin/stats
//	})
func (r *Router) Group(prefix string, routes func(group *Router)) {
	routes(&Router{
		version: r.version, app: r.app, prefix: r.prefix + "/" + strings.Trim(prefix, "/"),
		middlewares: slices.Clone(r.middlewares),
	})
}

// Use adds middlewares around the routes the router declares after it, inside those of app.Use, the first one
// outermost. A group starts with the middlewares of its router.
func (r *Router) Use(middlewares ...Middleware) {
	r.middlewares = append(r.middlewares, middlewares...)
}

func (r *Router) add(method, path string, serve handler) *Route {
	full := fmt.Sprintf("/v%d%s/%s", r.version, r.prefix, strings.Trim(path, "/"))
	route := &Route{
		Method: method, Path: strings.TrimSuffix(full, "/"), Version: r.version, handler: serve, app: r.app,
		middlewares: slices.Clone(r.middlewares), maxBody: maxBody,
	}
	route.segments = compilePath(route.Path)
	route.parameters = parametersOf(route.segments)
	route.chain = sync.OnceValue(route.wrap)
	r.app.addRoute(route)

	return route
}

// Use adds middlewares around this route only, inside those of app.Use and of its router, the first one
// outermost: orbel.Post(r, "/login", auth.Login).Use(app.Throttle("login", 5, time.Minute)). It panics once the API
// served its first request, as app.Use does.
func (route *Route) Use(middlewares ...Middleware) *Route {
	route.app.mustDeclare("Route.Use is called")
	route.middlewares = append(route.middlewares, middlewares...)

	return route
}

// Summary describes the route in one line, for orbel routes and the documentation.
func (route *Route) Summary(summary string) *Route {
	route.summary = summary

	return route
}

// MaxBody takes a JSON body of up to this number of bytes, 128 KiB by default: MaxBody(1 << 20) for 1 MiB. A form with
// files keeps its own limit of 10 MB.
func (route *Route) MaxBody(bytes int64) *Route {
	route.maxBody = bytes

	return route
}

// setInput reads the rules and the binding plan of the input struct of a typed handler.
func (route *Route) setInput(input reflect.Type) {
	route.rules = validation.RulesOf(reflect.Zero(input).Interface())
	route.input = newBinder(input)
}

// Description tells what a route does, for orbel routes.
type Description struct {
	// Summary is the line given to Route.Summary.
	Summary string
	// Handler is the name of the function that answers, such as users.Handler.Get.
	Handler string
	// Rules are the rules of each field of the input, as a validate tag writes them, after the rule of the type of
	// the field: "string,required,max=80".
	Rules map[string]string
}

// Describe tells what the route does, for orbel routes.
func (route *Route) Describe() Description {
	name := runtime.FuncForPC(reflect.ValueOf(route.function).Pointer()).Name()
	name = strings.TrimSuffix(name[strings.LastIndex(name, "/")+1:], "-fm")
	name = strings.NewReplacer("(*", "", ")", "").Replace(name)

	rules := map[string]string{}

	for _, field := range route.rules {
		rules[field.Name] = field.Tag()
	}

	return Description{Summary: route.summary, Handler: name, Rules: rules}
}
