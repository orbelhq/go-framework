package orbel

import (
	"cmp"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The router is the API's own, not http.ServeMux: it answers 404 and 405 as problem documents, OPTIONS with Allow
// by itself, takes the version from Accept-Version, and matches {id} and {..._id} to integers only.

// parameterPattern is a parameter segment of a route: {name}.
var parameterPattern = regexp.MustCompile(`^\{([^{}]+)\}$`)

// segment is one part of the path of a route, split once, when the route is declared.
type segment struct {
	// literal is the text of a fixed segment.
	literal string
	// name is the name of a parameter, "id" for {id}; empty for a fixed segment.
	name string
	// integer is true for a parameter that only matches integers: {id} and {..._id}.
	integer bool
}

// parameter is a parameter of a route and the index of its segment in the path.
type parameter struct {
	name    string
	index   int
	integer bool
}

// schemaType is the JSON Schema type of the parameter.
func (p parameter) schemaType() string {
	if p.integer {
		return "integer"
	}

	return "string"
}

// compilePath splits the path of a route into its segments. It panics on a parameter that is not {name}, or on a
// name that the path repeats, as http.ServeMux does: such a route could never be called as written.
func compilePath(path string) []segment {
	parts := strings.Split(path, "/")
	segments := make([]segment, len(parts))

	for i, part := range parts {
		segments[i] = compileSegment(path, part)
	}

	panicOnRepeatedName(path, parametersOf(segments))

	return segments
}

func compileSegment(path, part string) segment {
	if !strings.ContainsAny(part, "{}") {
		return segment{literal: part}
	}

	match := parameterPattern.FindStringSubmatch(part)

	if match == nil {
		panic(fmt.Sprintf("orbel: the route %s has a malformed parameter %q, write {name}", path, part))
	}

	return segment{name: match[1], integer: isID(match[1])}
}

// parametersOf lists the parameter segments, in the order of the path.
func parametersOf(segments []segment) []parameter {
	var parameters []parameter

	for i, segment := range segments {
		parameters = slices.Concat(parameters, parameterAt(segment, i))
	}

	return parameters
}

// parameterAt is the segment as a parameter at its index, none for a fixed segment.
func parameterAt(segment segment, index int) []parameter {
	if segment.name == "" {
		return nil
	}

	return []parameter{{name: segment.name, index: index, integer: segment.integer}}
}

func panicOnRepeatedName(path string, parameters []parameter) {
	names := make([]string, len(parameters))

	for i, parameter := range parameters {
		names[i] = parameter.name
	}

	slices.Sort(names)

	if name, repeated := firstRepeated(names); repeated {
		panic(fmt.Sprintf("orbel: the route %s names the parameter {%s} twice", path, name))
	}
}

// firstRepeated is the first name of a sorted list of names that repeats the one before it.
func firstRepeated(sorted []string) (string, bool) {
	previous := ""
	index := slices.IndexFunc(sorted, func(name string) bool {
		repeated := name == previous
		previous = name

		return repeated
	})

	if index < 0 {
		return "", false
	}

	return sorted[index], true
}

// addRoute registers a route in the tree of routes. It panics when a route of the same method already matches the
// same paths, as the second one could never be called.
func (a *App) addRoute(route *Route) {
	a.mustDeclare("a route is declared")
	a.routes = append(a.routes, route)
	a.tree.insert(route)
}

// canonical is the request on the path that the router matches: with the version of Accept-Version in front and
// without a slash at the end. The middlewares of app.Use, the handler and the log of its errors read that path, so
// that one that guards /v1/admin guards every way to ask for it.
func (a *App) canonical(r *http.Request) *http.Request {
	path := a.resolvePath(r)
	if path == r.URL.Path {
		return r
	}

	// A shallow copy, as http.StripPrefix makes: Clone would copy the headers too.
	resolved, target := *r, *r.URL
	target.Path, target.RawPath = path, ""
	resolved.URL = &target

	return &resolved
}

// resolvePath is the path of the request without a slash at the end, with the /v{n} prefix of the Accept-Version
// header when it has none.
func (a *App) resolvePath(r *http.Request) string {
	path := cmp.Or(strings.TrimSuffix(r.URL.Path, "/"), "/")
	version := strings.TrimPrefix(r.Header.Get("Accept-Version"), "v")

	if a.ignoresVersion(path) || !isDigits(version) {
		return path
	}

	return strings.TrimSuffix("/v"+version+path, "/")
}

// ignoresVersion tells whether Accept-Version leaves the path as it is: it has a version already, or it is /mcp.
func (a *App) ignoresVersion(path string) bool {
	return hasVersionPrefix(path) || a.servesMCP(path)
}

// hasVersionPrefix tells whether the path starts with /v and digits: /v1 or /v2/users.
func hasVersionPrefix(path string) bool {
	rest, ok := strings.CutPrefix(path, "/v")
	number, _, _ := strings.Cut(rest, "/")

	return ok && isDigits(number)
}

func isDigits(text string) bool {
	return text != "" && strings.Trim(text, "0123456789") == ""
}

// match finds the route of the method and the path and returns the segments of the path. When none matches, allow
// lists the methods of the path, empty for a path that no route has. It walks the tree of routes once per segment:
// O(segments), whatever the number of routes.
func (a *App) match(method, path string) (route *Route, parts, allow []string) {
	parts = strings.Split(path, "/")
	endpoint := a.tree.find(parts)

	if endpoint == nil {
		return nil, nil, nil
	}

	route = endpoint.route(method)

	if route == nil {
		return nil, nil, endpoint.allow
	}

	return route, parts, nil
}

// setPathValues gives the request the parameters of the route, read from the segments of its path.
func (route *Route) setPathValues(r *http.Request, parts []string) {
	for _, parameter := range route.parameters {
		r.SetPathValue(parameter.name, parts[parameter.index])
	}
}

// isInteger tells whether a segment is a whole number that fits an int: a larger one matches no route, instead of
// reaching the handler as 0.
func isInteger(segment string) bool {
	_, err := strconv.Atoi(segment)

	return err == nil && isDigits(segment)
}

// isID is true for the parameters that hold an id, which only match integers: {id} and {user_id}.
func isID(name string) bool {
	return name == "id" || strings.HasSuffix(name, "_id")
}

// path is the path of the route with the value of each parameter filled in.
func (route *Route) path(value func(name string) string) string {
	parts := make([]string, len(route.segments))

	for i, segment := range route.segments {
		parts[i] = segment.literal
	}

	for _, parameter := range route.parameters {
		parts[parameter.index] = value(parameter.name)
	}

	return strings.Join(parts, "/")
}

// ownID is the {id} that ends the path: the resource that a unique rule leaves out. It is 0 on any other route, so
// that POST /users/{id}/posts does not leave out the post that has the id of the user.
func (route *Route) ownID(r *http.Request) int {
	last := len(route.segments) - 1
	if !slices.Contains(route.parameters, parameter{name: "id", index: last, integer: true}) {
		return 0
	}

	id, _ := strconv.Atoi(r.PathValue("id"))

	return id
}
