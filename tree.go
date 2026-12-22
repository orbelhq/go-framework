package orbel

import (
	"cmp"
	"fmt"
	"net/http"
	"slices"

	"github.com/orbelhq/go-framework/internal/validation"
)

// node is a segment of the tree of routes. A path is matched one segment at a time, the most specific child first:
// a fixed segment, then an integer parameter, then a text parameter, which never matches an empty segment nor one
// that is not UTF-8 or holds a NUL character. So /tags/me wins over /tags/{slug} whatever the order of declaration,
// and /tags//x matches no route.
type node struct {
	literals map[string]*node
	integer  *node
	text     *node
	// routes are the routes that end at this node, by method; methods keeps their order of declaration.
	routes  map[string]*Route
	methods []string
	// allow is the Allow header of the node, computed when a route is added.
	allow []string
}

func newNode() *node {
	return &node{literals: map[string]*node{}, routes: map[string]*Route{}}
}

// insert adds the route at the end of its segments, creating the nodes it needs.
func (n *node) insert(route *Route) {
	end := n

	for _, segment := range route.segments {
		end = end.child(segment)
	}

	end.add(route)
}

// child is the node of the segment under this one, created when missing. {id} and {user_id} share the node of
// integers, {slug} and {name} that of texts: they match the same paths.
func (n *node) child(segment segment) *node {
	switch {
	case segment.integer:
		return orNew(&n.integer)
	case segment.name != "":
		return orNew(&n.text)
	}

	n.literals[segment.literal] = cmp.Or(n.literals[segment.literal], newNode())

	return n.literals[segment.literal]
}

// orNew is the node of the slot, created when the slot is empty.
func orNew(slot **node) *node {
	*slot = cmp.Or(*slot, newNode())

	return *slot
}

func (n *node) add(route *Route) {
	if n.routes[route.Method] != nil {
		panic(fmt.Sprintf("orbel: the route %s %s is declared twice", route.Method, route.Path))
	}

	n.routes[route.Method] = route
	n.methods = append(n.methods, route.Method)
	n.allow = allowedMethods(n.methods)
}

// find is the node where the segments end, nil when no route ends there. It tries the children of each segment in
// their order and goes back to the next one on a dead end: /tags/me/x reaches /tags/{slug}/x.
func (n *node) find(parts []string) *node {
	switch {
	case n == nil:
		return nil
	case len(parts) == 0:
		return n.endpoint()
	}

	return firstFound(n.children(parts[0]), parts[1:])
}

func firstFound(candidates [3]*node, rest []string) *node {
	var found *node

	for i := 0; i < len(candidates) && found == nil; i++ {
		found = candidates[i].find(rest)
	}

	return found
}

// children are the nodes that the segment can enter, the most specific first, nil where it cannot.
func (n *node) children(part string) [3]*node {
	return [3]*node{n.literals[part], when(isInteger(part), n.integer), when(isTextSegment(part), n.text)}
}

// isTextSegment tells whether a segment fills a text parameter: not empty, UTF-8 without a NUL character, as the
// input takes it.
func isTextSegment(part string) bool {
	return part != "" && validation.IsText(part)
}

// when is the node if the condition holds, nil otherwise.
func when(condition bool, child *node) *node {
	if !condition {
		return nil
	}

	return child
}

// endpoint is the node if a route ends at it.
func (n *node) endpoint() *node {
	if len(n.routes) == 0 {
		return nil
	}

	return n
}

// route is the route of the method; HEAD falls back to GET.
func (n *node) route(method string) *Route {
	if method == http.MethodHead {
		return cmp.Or(n.routes[method], n.routes[http.MethodGet])
	}

	return n.routes[method]
}

// allowedMethods lists the methods in their order of declaration, with HEAD next to GET and OPTIONS last.
func allowedMethods(methods []string) []string {
	allow := slices.Clone(methods)

	if i := slices.Index(allow, http.MethodGet); i >= 0 {
		allow = slices.Insert(allow, i+1, http.MethodHead)
	}

	return append(allow, http.MethodOptions)
}
