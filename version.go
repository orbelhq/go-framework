package orbel

import (
	"cmp"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	// versionPrefix is the start of a path that names its version: /v1 or /v2/users.
	versionPrefix = regexp.MustCompile(`^/v[0-9]+(/|$)`)
	// versionNumber is the value of an Accept-Version header: 1 or v1.
	versionNumber = regexp.MustCompile(`^v?([0-9]+)$`)
	// webPage is an address that a Link header holds as it is.
	webPage = regexp.MustCompile(`^https?://[^\s<>"]+$`)
)

// version is a version of the API: when it was deprecated, and when it stops answering, zero when it does not.
type version struct {
	since  time.Time
	sunset time.Time
	// link is the Link header of the page that explains the end of the version, empty without one.
	link string
}

// Version mounts routes in version n, under /v{n}, for an API that has no folder of domains, such as that of a test:
//
//	app.Version(1, orbel.Routes{orbel.Get("/ping", ping)})
func (a *App) Version(n int, domains ...Routes) {
	a.mustDeclare("Version")

	if n < 1 || a.versions[n] != nil {
		a.refuse("the version %d is below 1 or declared twice", n)
	}

	a.versions[n] = &version{}
	a.mount(versioned(n), domains)
}

// versioned is the place of the routes of version n: under /v{n}.
func versioned(n int) scope {
	return scope{version: n, prefix: "/v" + strconv.Itoa(n)}
}

// Routes mounts routes without a version, at the path that they give: a webhook, whose address another service holds.
// The function that gives them is not named Routes, which is the entry that Domains serves in each version.
//
//	app.Routes(payments.Webhooks(app)) // POST /webhooks/stripe
func (a *App) Routes(domains ...Routes) {
	a.mustDeclare("Routes")
	a.mount(scope{}, domains)
}

// rawMethods are the methods that App.Handle takes: HEAD runs GET, and the API answers OPTIONS itself.
var rawMethods = []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

// Handle mounts a standard handler, which reads the request and writes its answer itself: the metrics of a library, a
// profile, or a webhook that signs the bytes of its body.
//
//	app.Handle("GET", "/metrics", promhttp.Handler())
//	app.Handle("GET", "/debug/pprof/{profile}", onlyAdmins(http.HandlerFunc(pprof.Index)))
//
// It runs inside the middlewares of app.Use, with the request id and the timeouts of the API, and reads a parameter of
// its path with r.PathValue. The body it reads is capped at 1 MiB, enough for a webhook and none for a GET of metrics;
// raise it with MaxBody: app.Handle("POST", "/hooks", h).MaxBody(10 << 20). A read past the cap gives
// *http.MaxBytesError, for the handler to answer 413. The rest is its own: it guards itself, and is in no OpenAPI
// document. An answer longer than Timeouts.Write is cut, but its context goes on, for a stream: a handler that reads
// the database asks for the deadline of the other routes, app.Handle("POST", "/hooks", h).Deadline().
func (a *App) Handle(method, path string, handler http.Handler) RawRoute {
	a.mustDeclare("Handle")

	if handler == nil || !slices.Contains(rawMethods, method) {
		a.refuse("%s %s needs a handler and one of the methods %s", method, path, strings.Join(rawMethods, ", "))

		return RawRoute{&mountedRoute{}}
	}

	route := &mountedRoute{Route: Route{Method: method, Path: path, name: rawName(handler)}, raw: handler}
	a.add(route)

	return RawRoute{route}
}

// rawName is the name of a function, or the type of another handler.
func rawName(handler http.Handler) string {
	if reflect.TypeOf(handler).Kind() == reflect.Func {
		return nameOf(handler)
	}

	return reflect.TypeOf(handler).String()
}

// mountedRoute is a route at its place in the API, its path whole: what the tree, the server and the tools hold.
type mountedRoute struct {
	Route

	version int
	// raw is the handler of App.Handle, which writes its answer itself: it has neither input nor output.
	raw http.Handler
	// isBounded tells whether the context of a raw handler ends at the deadline of a request.
	isBounded bool
	segments  []segment
	chain     http.Handler
}

// mount adds the routes of the domains at a place of the API.
func (a *App) mount(at scope, domains []Routes) {
	for _, routes := range domains {
		for _, route := range routes.mount(at) {
			a.add(route)
		}
	}
}

// Deprecate announces that a version is deprecated since a date, and when it stops answering; a zero sunset means not
// decided yet:
//
//	app.Deprecate(1, time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC))
//
// Every answer of its routes then carries the Deprecation header (RFC 9745) and the Sunset header (RFC 8594).
func (a *App) Deprecate(n int, since, sunset time.Time) {
	a.mustDeclare("Deprecate")

	declared := a.versions[n]
	if declared == nil {
		a.refuse("the version %d is not open: call app.Versions(%d) before what names it", n, n)

		return
	}

	if !sunset.IsZero() && sunset.Before(since) {
		a.refuse("the version %d stops before it is deprecated", n)
	}

	declared.since, declared.sunset = since, sunset
}

// DeprecationLink links the page that explains the end of a version that is deprecated, such as its changes, on every
// answer of its routes:
//
//	app.DeprecationLink(1, "https://example.com/changes/v2")
func (a *App) DeprecationLink(n int, page string) {
	a.mustDeclare("DeprecationLink")

	declared := a.versions[n]
	if declared == nil || declared.since.IsZero() {
		a.refuse("the version %d has a deprecation link before it is deprecated", n)

		return
	}

	if !webPage.MatchString(page) {
		a.refuse("%q is no link: write it https://...", page)
	}

	declared.link = page
}

// announce adds the Deprecation and Sunset headers of a deprecated version, and the Link to its page, which explains
// the end of the version too once it has one (RFC 9745 §3, RFC 8594 §6). A route without a version has none.
func (v *version) announce(header http.Header) {
	if v == nil {
		return
	}

	if !v.since.IsZero() {
		header.Set("Deprecation", "@"+strconv.FormatInt(v.since.Unix(), 10))
	}

	relation := "deprecation"

	if !v.sunset.IsZero() {
		header.Set("Sunset", v.sunset.UTC().Format(http.TimeFormat))

		relation = "deprecation sunset"
	}

	if v.link != "" {
		header.Add("Link", "<"+v.link+`>; rel="`+relation+`"`)
	}
}

// add checks a mounted route and adds it to the tree: what is wrong with it stops the start.
func (a *App) add(route *mountedRoute) {
	err := route.prepare()
	err = cmp.Or(err, a.tree.insert(route))

	if err != nil {
		a.refuse("%s: %w", route, err)
	}

	route.chain = wrap(a.handle(route), route.guards.middlewares)
	a.routes = append(a.routes, route)
	a.addTool(route)
}

// prepare reads the path of a mounted route and checks the types of its handler against it.
func (route *mountedRoute) prepare() error {
	segments, err := readPath(route.Path)
	route.segments = segments

	if route.raw != nil {
		return err
	}

	return cmp.Or(err, route.input.check(route), route.output.err, route.checkPrecondition(), route.checkIdempotency(),
		route.checkCaching())
}

// checkPrecondition refuses a precondition that no request could meet.
func (route *mountedRoute) checkPrecondition() error {
	if route.Method == http.MethodGet && route.precondition != unchecked {
		return errors.New("only a write checks If-Match")
	}

	if route.isTool && route.precondition == required {
		return errors.New("an AI agent sends no If-Match")
	}

	return nil
}

// canonical is the request on the path that the router matches: without a slash at the end, and with the version of
// Accept-Version in front when no route has the path as it was sent. The middlewares and the handler read that path.
func (s *server) canonical(r *http.Request) *http.Request {
	path := strings.TrimSuffix(r.URL.EscapedPath(), "/")

	if chosen := versionNumber.FindStringSubmatch(r.Header.Get("Accept-Version")); chosen != nil && s.lacks(path) {
		path = "/v" + chosen[1] + path
	}

	if path == r.URL.EscapedPath() || path == "" {
		return r
	}

	return onPath(r, path)
}

// lacks tells whether neither a route nor a version has the path.
func (s *server) lacks(path string) bool {
	parts, isPath := splitPath(path)

	return !versionPrefix.MatchString(path) && !s.app.servesMCP(path) && (!isPath || s.tree.find(parts) == nil)
}

// onPath is a shallow copy of the request on another path, as http.StripPrefix makes: Clone would copy the headers too.
func onPath(r *http.Request, escaped string) *http.Request {
	moved, target := *r, *r.URL
	target.Path, _ = url.PathUnescape(escaped)
	target.RawPath = escaped
	moved.URL = &target

	return &moved
}
