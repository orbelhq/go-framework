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

var versionPrefix = regexp.MustCompile(`^/v[0-9]+(/|$)`)

// segment is one part of the path of a route, split once, when the route is declared.
type segment struct {
	// literal is the text of a fixed segment.
	literal string
	// name is the name of a parameter, "id" for {id}; empty for a fixed segment.
	name string
	// integer is true for a parameter that only matches integers: {id} and {..._id}.
	integer bool
}

// compilePath splits the path of a route into its segments. It panics on a parameter that is not {name}, or on a
// name that the path repeats, as http.ServeMux does: such a route could never be called as written.
func compilePath(path string) []segment {
	parts := strings.Split(path, "/")
	segments := make([]segment, len(parts))
	names := map[string]bool{}

	for i, part := range parts {
		segments[i] = compileSegment(path, part)
		name := segments[i].name

		if name != "" && names[name] {
			panic(fmt.Sprintf("orbel: the route %s names the parameter {%s} twice", path, name))
		}

		names[name] = true
	}

	return segments
}

func compileSegment(path, part string) segment {
	inner, opened := strings.CutPrefix(part, "{")
	name, closed := strings.CutSuffix(inner, "}")

	switch {
	case !strings.ContainsAny(part, "{}"):
		return segment{literal: part}
	case !opened || !closed || name == "" || strings.ContainsAny(name, "{}"):
		panic(fmt.Sprintf("orbel: the route %s has a malformed parameter %q, write {name}", path, part))
	}

	return segment{name: name, integer: isID(name)}
}

// pattern is the shape of the path that requests match, the same for /users/{id} and /users/{user_id}.
func pattern(segments []segment) string {
	parts := make([]string, len(segments))

	for i, segment := range segments {
		switch {
		case segment.integer:
			parts[i] = "{int}"
		case segment.name != "":
			parts[i] = "{}"
		default:
			parts[i] = segment.literal
		}
	}

	return strings.Join(parts, "/")
}

// addRoute registers a route, indexed by its number of segments. It panics when a route of the same method
// already matches the same paths, as the second one could never be called.
func (a *App) addRoute(route *Route) {
	shape := pattern(route.segments)
	sameLength := a.bySize[len(route.segments)]

	if slices.ContainsFunc(sameLength, func(other *Route) bool {
		return other.Method == route.Method && pattern(other.segments) == shape
	}) {
		panic(fmt.Sprintf("orbel: the route %s %s is declared twice", route.Method, route.Path))
	}

	if a.bySize == nil {
		a.bySize = map[int][]*Route{}
	}

	a.routes = append(a.routes, route)
	a.bySize[len(route.segments)] = append(sameLength, route)
}

// resolveVersion adds the /v{n} prefix of the Accept-Version header to a path that has none.
func resolveVersion(r *http.Request) string {
	path := cmp.Or(strings.TrimSuffix(r.URL.Path, "/"), "/")
	version := strings.TrimPrefix(r.Header.Get("Accept-Version"), "v")

	if versionPrefix.MatchString(path) || version == "" {
		return path
	}

	if _, err := strconv.Atoi(version); err != nil {
		return path
	}

	return strings.TrimSuffix("/v"+version+path, "/")
}

// match finds the route of the method and the path, among those with as many segments, and returns the segments of
// the path. When none matches, allow lists the methods of the path, empty for a path that no route has. Nothing is
// allocated for a route that does not match.
func (a *App) match(method, path string) (route *Route, parts, allow []string) {
	parts = strings.Split(path, "/")

	var onPath []*Route

	for _, candidate := range a.bySize[len(parts)] {
		if !candidate.matches(parts) {
			continue
		}

		if candidate.Method == method || method == http.MethodHead && candidate.Method == http.MethodGet {
			return candidate, parts, nil
		}

		onPath = append(onPath, candidate)
	}

	if len(onPath) == 0 {
		return nil, nil, nil
	}

	return nil, nil, allowedMethods(onPath)
}

// matches tells whether the segments of a path, as many as those of the route, are this route.
func (route *Route) matches(parts []string) bool {
	for i, segment := range route.segments {
		switch {
		case segment.name == "" && segment.literal != parts[i]:
			return false
		case segment.integer && !isInteger(parts[i]):
			return false
		}
	}

	return true
}

// setPathValues gives the request the parameters of the route, read from the segments of its path.
func (route *Route) setPathValues(r *http.Request, parts []string) {
	for i, segment := range route.segments {
		if segment.name != "" {
			r.SetPathValue(segment.name, parts[i])
		}
	}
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
	parts := make([]string, len(route.segments))

	for i, segment := range route.segments {
		parts[i] = segment.literal

		if segment.name != "" {
			parts[i] = value(segment.name)
		}
	}

	return strings.Join(parts, "/")
}
