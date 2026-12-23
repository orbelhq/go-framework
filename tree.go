package orbel

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"slices"
)

// node is a segment of the tree of routes. A path is matched one segment at a time, a literal before the parameter: so
// /tags/me wins over /tags/{slug} whatever the order of declaration.
type node struct {
	literals  map[string]*node
	parameter *node
	// segment is the parameter that leads to this node.
	segment segment
	// routes are the routes that end at this node, in their order of declaration.
	routes []*mountedRoute
}

func newNode(segment segment) *node {
	return &node{literals: map[string]*node{}, segment: segment}
}

// insert adds the route at the end of its segments, creating the nodes it needs. It refuses a route that another one
// hides: the same method and path, or another parameter at the same place.
func (n *node) insert(route *mountedRoute) error {
	end := n

	for _, segment := range route.segments {
		next, err := end.child(segment)
		if err != nil {
			return err
		}

		end = next
	}

	if end.route(route.Method) != nil {
		return errors.New("it is declared twice")
	}

	end.routes = append(end.routes, route)

	return nil
}

// child is the node of the segment under this one, created when missing.
func (n *node) child(segment segment) (*node, error) {
	if segment.name == "" {
		n.literals[segment.literal] = cmp.Or(n.literals[segment.literal], newNode(segment))

		return n.literals[segment.literal], nil
	}

	n.parameter = cmp.Or(n.parameter, newNode(segment))
	if n.parameter.segment != segment {
		return nil, fmt.Errorf("{%s} is {%s} in another route: one place has one parameter, of one type",
			segment, n.parameter.segment)
	}

	return n.parameter, nil
}

// String is the parameter as a path writes it, without its braces: id:int.
func (s segment) String() string {
	if s.kind == "" {
		return s.name
	}

	return s.name + ":" + s.kind
}

// find is the node where the segments end, nil when no route ends there. It goes back to the parameter on a dead end of
// the literal: /tags/me/x reaches /tags/{slug}/x.
func (n *node) find(parts []string) *node {
	if len(parts) == 0 {
		return n.endpoint()
	}

	if literal := n.literals[parts[0]]; literal != nil {
		if found := literal.find(parts[1:]); found != nil {
			return found
		}
	}

	if n.takes(parts[0]) {
		return n.parameter.find(parts[1:])
	}

	return nil
}

// endpoint is the node when a route ends at it.
func (n *node) endpoint() *node {
	if len(n.routes) == 0 {
		return nil
	}

	return n
}

// takes tells whether the parameter under the node takes the segment.
func (n *node) takes(part string) bool {
	return n.parameter != nil && parameterKinds[n.parameter.segment.kind].takes(part)
}

// route is the route of the method; HEAD falls back to GET.
func (n *node) route(method string) *mountedRoute {
	if method == http.MethodHead {
		method = http.MethodGet
	}

	if i := slices.IndexFunc(n.routes, func(route *mountedRoute) bool { return route.Method == method }); i >= 0 {
		return n.routes[i]
	}

	return nil
}

// allow lists the methods of the path in their order of declaration, with HEAD next to GET and OPTIONS last.
func (n *node) allow() []string {
	var methods []string

	for _, route := range n.routes {
		methods = append(methods, route.Method)

		if route.Method == http.MethodGet {
			methods = append(methods, http.MethodHead)
		}
	}

	return append(methods, http.MethodOptions)
}
