package orbel

import (
	"fmt"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/validation"
)

var integerSegment = regexp.MustCompile(`^[0-9]+$`)

// Action answers a route: it returns what goes in {"data": ...}, or an error.
type Action func(r *Request) (any, error)

// Router declares the routes of one version of the API, served under /v{n}.
type Router struct {
	version int
	routes  *[]*Route
}

// Route is one method and path of the API, with its action, summary and rules.
type Route struct {
	Method   string
	Path     string
	Version  int
	action   Action
	summary  string
	rules    Rules
	segments []string
}

// Get declares a GET route: r.Get("/users/{id}", user.Show). {id} and {..._id} only match integers.
func (r *Router) Get(path string, action Action) *Route {
	return r.add("GET", path, action)
}

// Post declares a POST route; what it returns answers 201 with a Location header.
func (r *Router) Post(path string, action Action) *Route {
	return r.add("POST", path, action)
}

// Put declares a PUT route.
func (r *Router) Put(path string, action Action) *Route {
	return r.add("PUT", path, action)
}

// Patch declares a PATCH route.
func (r *Router) Patch(path string, action Action) *Route {
	return r.add("PATCH", path, action)
}

// Delete declares a DELETE route; an action that returns nil answers 204.
func (r *Router) Delete(path string, action Action) *Route {
	return r.add("DELETE", path, action)
}

func (r *Router) add(method, path string, action Action) *Route {
	full := fmt.Sprintf("/v%d/%s", r.version, strings.Trim(path, "/"))
	route := &Route{Method: method, Path: strings.TrimSuffix(full, "/"), Version: r.version, action: action}
	route.segments = strings.Split(route.Path, "/")
	*r.routes = append(*r.routes, route)

	return route
}

// Summary describes the route in one line, for orbel routes and the documentation.
func (route *Route) Summary(summary string) *Route {
	route.summary = summary

	return route
}

// Rules validates the input of the route: the JSON body, or the query string of a GET. Only these fields reach
// the action; an invalid input answers 422.
func (route *Route) Rules(rules Rules) *Route {
	for _, fieldRules := range rules {
		validation.Parse(fieldRules)
	}

	route.rules = rules

	return route
}

// Describe returns the summary, the rules and the name of the action, for orbel routes.
func (route *Route) Describe() (summary string, rules Rules, action string) {
	name := runtime.FuncForPC(reflect.ValueOf(route.action).Pointer()).Name()
	name = strings.TrimSuffix(name[strings.LastIndex(name, "/")+1:], "-fm")
	name = strings.NewReplacer("(*", "", ")", "").Replace(name)

	return route.summary, route.rules, name
}

// match returns the parameters of the path, or false when the path is not this route.
func (route *Route) match(segments []string) (map[string]string, bool) {
	if len(segments) != len(route.segments) {
		return nil, false
	}

	params := map[string]string{}

	for i, segment := range route.segments {
		name, isParam := strings.CutPrefix(segment, "{")

		if !isParam {
			if segment != segments[i] {
				return nil, false
			}

			continue
		}

		name = strings.TrimSuffix(name, "}")

		if isInteger(name) && !integerSegment.MatchString(segments[i]) {
			return nil, false
		}

		params[name] = segments[i]
	}

	return params, true
}

// isInteger is true for the parameters that hold an id: {id} and {user_id}.
func isInteger(name string) bool {
	return name == "id" || strings.HasSuffix(name, "_id")
}

// allowed lists the methods of the routes, with HEAD next to GET and OPTIONS last.
func allowed(routes []*Route) []string {
	var methods []string

	for _, route := range routes {
		if !slices.Contains(methods, route.Method) {
			methods = append(methods, route.Method)
		}

		if route.Method == "GET" && !slices.Contains(methods, "HEAD") {
			methods = append(methods, "HEAD")
		}
	}

	return append(methods, "OPTIONS")
}

// path is the path of the route with its parameters filled in.
func (route *Route) path(params map[string]string) string {
	segments := make([]string, len(route.segments))

	for i, segment := range route.segments {
		if name, ok := strings.CutPrefix(segment, "{"); ok {
			segment = params[strings.TrimSuffix(name, "}")]
		}

		segments[i] = segment
	}

	return strings.Join(segments, "/")
}
