package orbel

import (
	"fmt"
	"net/http"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/orbelhq/go-framework/internal/validation"
)

// Handler answers a route: it returns what goes in {"data": ...}, or an error.
type Handler func(r *Request) (any, error)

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
	handler         Handler
	summary         string
	rules           validation.Rules
	input           reflect.Type
	requiresSession bool
	isTool          bool
	paginated       bool
	example         any
	segments        []string
	middlewares     []Middleware
	build           sync.Once
	chain           http.Handler
}

// Get declares a GET route: r.Get("/users/{id}", user.Show). {id} and {..._id} only match integers.
func (r *Router) Get(path string, handler Handler) *Route {
	return r.add(http.MethodGet, path, handler)
}

// Post declares a POST route; a handler that creates a resource returns orbel.Created, for 201 with its Location.
func (r *Router) Post(path string, handler Handler) *Route {
	return r.add(http.MethodPost, path, handler)
}

// Put declares a PUT route.
func (r *Router) Put(path string, handler Handler) *Route {
	return r.add(http.MethodPut, path, handler)
}

// Patch declares a PATCH route.
func (r *Router) Patch(path string, handler Handler) *Route {
	return r.add(http.MethodPatch, path, handler)
}

// Delete declares a DELETE route; a handler that returns nil answers 204.
func (r *Router) Delete(path string, handler Handler) *Route {
	return r.add(http.MethodDelete, path, handler)
}

// Group declares routes under a prefix, with the middlewares of the router and those the group adds with Use:
//
//	r.Group("/admin", func(admin *orbel.Router) {
//		admin.Use(adminOnly)
//		admin.Get("/stats", stats.Show) // GET /v1/admin/stats
//	})
func (r *Router) Group(prefix string, routes func(r *Router)) {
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

func (r *Router) add(method, path string, handler Handler) *Route {
	full := fmt.Sprintf("/v%d%s/%s", r.version, r.prefix, strings.Trim(path, "/"))
	route := &Route{
		Method: method, Path: strings.TrimSuffix(full, "/"), Version: r.version, handler: handler,
		middlewares: slices.Clone(r.middlewares),
	}
	route.segments = strings.Split(route.Path, "/")
	r.app.routes = append(r.app.routes, route)

	return route
}

// Paginated declares that the route answers a page: it reads ?page= and ?per_page=, which the handler gets with
// r.Page() and the OpenAPI document and the MCP tool declare. A page out of range answers 400. Another route never
// reads them, so its input may have a field named page.
func (route *Route) Paginated() *Route {
	route.paginated = true

	return route
}

// Use adds middlewares around this route only, inside those of app.Use and of its router, the first one
// outermost: r.Post("/login", auth.Login).Use(app.Throttle("login", 5, time.Minute)).
func (route *Route) Use(middlewares ...Middleware) *Route {
	route.middlewares = append(route.middlewares, middlewares...)

	return route
}

// Summary describes the route in one line, for orbel routes and the documentation.
func (route *Route) Summary(summary string) *Route {
	route.summary = summary

	return route
}

// Input declares the input of the route, a struct with validate tags: the JSON body, or the query string of a
// GET. Its fields are validated, an invalid input answers 422, and the handler reads it with orbel.Input:
//
//	r.Post("/users", user.Create).Input(users.CreateParams{})
func (route *Route) Input(input any) *Route {
	route.rules = validation.RulesOf(input)
	route.input = reflect.TypeOf(input)

	return route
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
	name := runtime.FuncForPC(reflect.ValueOf(route.handler).Pointer()).Name()
	name = strings.TrimSuffix(name[strings.LastIndex(name, "/")+1:], "-fm")
	name = strings.NewReplacer("(*", "", ")", "").Replace(name)

	rules := map[string]string{}

	for field, fieldRules := range route.rules {
		texts := make([]string, len(fieldRules))

		for i, rule := range fieldRules {
			texts[i] = rule.String()
		}

		rules[field] = strings.Join(texts, ",")
	}

	return Description{Summary: route.summary, Handler: name, Rules: rules}
}

// match returns the parameters of the path, or false when the path is not this route.
func (route *Route) match(segments []string) (map[string]string, bool) {
	if len(segments) != len(route.segments) {
		return nil, false
	}

	params := map[string]string{}

	for i, segment := range route.segments {
		name, isParam := parameter(segment)

		switch {
		case !isParam && segment != segments[i]:
			return nil, false
		case isParam && isID(name) && !isInteger(segments[i]):
			return nil, false
		case isParam:
			params[name] = segments[i]
		}
	}

	return params, true
}

// parameter is the name of a path parameter, "id" for the segment {id}; false for a fixed segment.
func parameter(segment string) (string, bool) {
	name, isParam := strings.CutPrefix(segment, "{")

	return strings.TrimSuffix(name, "}"), isParam
}

// isInteger tells whether a segment is a whole number that fits an int: a larger one matches no route, instead of
// reaching the handler as 0.
func isInteger(segment string) bool {
	if segment == "" || segment[0] < '0' || segment[0] > '9' {
		return false
	}

	_, err := strconv.Atoi(segment)

	return err == nil
}

// isID is true for the parameters that hold an id, which only match integers: {id} and {user_id}.
func isID(name string) bool {
	return name == "id" || strings.HasSuffix(name, "_id")
}

// allowedMethods lists the methods of the routes, with HEAD next to GET and OPTIONS last.
func allowedMethods(routes []*Route) []string {
	var methods []string

	for _, route := range routes {
		if !slices.Contains(methods, route.Method) {
			methods = append(methods, route.Method)
		}

		if route.Method == http.MethodGet && !slices.Contains(methods, http.MethodHead) {
			methods = append(methods, http.MethodHead)
		}
	}

	return append(methods, http.MethodOptions)
}

// path is the path of the route with the value of each parameter filled in.
func (route *Route) path(value func(name string) string) string {
	segments := make([]string, len(route.segments))

	for i, segment := range route.segments {
		if name, isParam := parameter(segment); isParam {
			segment = value(name)
		}

		segments[i] = segment
	}

	return strings.Join(segments, "/")
}
