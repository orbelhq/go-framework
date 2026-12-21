package orbel

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"

	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/internal/validation"
	"github.com/orbelhq/go-framework/problem"
)

var versionPrefix = regexp.MustCompile(`^/v[0-9]+(/|$)`)

// maxBody is the largest JSON body read, 1 MB; maxForm the largest multipart/form-data body, 10 MB.
const (
	maxBody = 1 << 20
	maxForm = 10 << 20
)

// ServeHTTP answers a request with an X-Request-Id: GET /health, then the middlewares and the route that matches
// the path and the method.
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r = withRequestID(w, r)
	setDefaultHeaders(w.Header(), r)
	defer a.recoverPanic(w, r)
	a.logRequest(w, r, a.dispatch)
}

// recoverPanic answers a panic of a handler with a 500 problem, logged with its stack like any internal error.
// http.ErrAbortHandler still aborts the connection.
func (a *App) recoverPanic(w http.ResponseWriter, r *http.Request) {
	value := recover()

	if value == nil {
		return
	}

	// An abort, even wrapped, goes on to net/http, which stops the connection.
	if err, ok := value.(error); ok && errors.Is(err, http.ErrAbortHandler) {
		panic(value)
	}

	a.writeError(w, r, fmt.Errorf("panic: %v\n%s", value, debug.Stack()))
}

func (a *App) dispatch(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/health" && reads(r.Method) {
		w.Header().Set("Cache-Control", "no-store")
		a.writeJSON(w, r, http.StatusOK, map[string]any{"data": map[string]string{"status": "ok"}})

		return
	}

	if a.serveDocs(w, r) {
		return
	}

	a.chain.ServeHTTP(w, r)
}

// route answers with the route that matches the path and the method; else OPTIONS on a known path answers 204 with
// Allow, another method 405, and an unknown path 404.
func (a *App) route(w http.ResponseWriter, r *http.Request) {
	if a.serveMCP(w, r) {
		return
	}

	path := resolveVersion(r)
	route, params, allow := a.match(r.Method, path)

	switch {
	case route != nil:
		for name, value := range params {
			r.SetPathValue(name, value)
		}

		route.served(a).ServeHTTP(w, r)
	case len(allow) == 0:
		a.writeError(w, r, problem.Newf(http.StatusNotFound, "No route matches %q.", path))
	case r.Method == http.MethodOptions:
		w.Header().Set("Allow", strings.Join(allow, ", "))
		w.WriteHeader(http.StatusNoContent)
	default:
		err := problem.Newf(http.StatusMethodNotAllowed, "Method %s is not allowed on %q.", r.Method, path)
		err.Headers = map[string]string{"Allow": strings.Join(allow, ", ")}
		a.writeError(w, r, err)
	}
}

// served is the route inside its own middlewares, built once, at its first request: a middleware is called once,
// as the standard func(http.Handler) http.Handler expects, and keeps its state from one request to the next.
func (route *Route) served(a *App) http.Handler {
	route.build.Do(func() {
		route.chain = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := a.serve(w, r, route); err != nil {
				a.writeError(w, r, err)
			}
		})

		for _, middleware := range slices.Backward(route.middlewares) {
			route.chain = middleware(route.chain)
		}
	})

	return route.chain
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

// match finds the route of the method and the path, with its path parameters. When none matches, allow lists the
// methods of the path, empty for a path that no route has.
func (a *App) match(method, path string) (*Route, map[string]string, []string) {
	segments := strings.Split(path, "/")

	var onPath []*Route

	for _, route := range a.routes {
		params, ok := route.match(segments)

		if ok && (route.Method == method || method == http.MethodHead && route.Method == http.MethodGet) {
			return route, params, nil
		}

		if ok {
			onPath = append(onPath, route)
		}
	}

	if len(onPath) == 0 {
		return nil, nil, nil
	}

	return nil, nil, allowedMethods(onPath)
}

// serve validates the input, calls the handler and writes its result.
func (a *App) serve(w http.ResponseWriter, r *http.Request, route *Route) error {
	a.announceDeprecation(w.Header(), route.Version)

	defer removeFiles(r)

	request, err := a.prepare(r, route)
	if err != nil {
		return err
	}

	result, err := route.handler(request)
	if err != nil {
		return err
	}

	return writeResult(w, r, result)
}

// prepare checks the session and the input of the request, then gives it to the handler.
func (a *App) prepare(r *http.Request, route *Route) (*Request, error) {
	session, err := a.authenticate(r, route)
	if err != nil {
		return nil, err
	}

	request, err := a.request(r, route)
	if err != nil {
		return nil, err
	}

	request.session = session

	return request, nil
}

// writeResult writes what the handler returned: a *Response as it says, nil as 204, any other value as 200. A
// response that sets a cookie is never stored by a cache. A 200 to a GET answers with the ETag of its body, and
// 304 without the body when If-None-Match already names it. A value that encoding/json cannot encode is an error,
// written before anything of the response.
func writeResult(w http.ResponseWriter, r *http.Request, result any) error {
	response := responseOf(result)

	if response.Data == nil {
		response.writeHeader(w, http.StatusNoContent)

		return nil
	}

	content, err := json.Marshal(envelope(response.Data))
	if err != nil {
		return fmt.Errorf("orbel: the response cannot be JSON: %w", err)
	}

	w.Header().Set("Content-Type", "application/json")
	status := cmp.Or(response.Status, http.StatusOK)
	gzip := gzipFor(w.Header(), r, len(content))

	if status == http.StatusOK && notModified(w, r, entityTag(content), gzip) {
		return nil
	}

	if gzip {
		content = compress(w.Header(), content)
	}

	response.writeHeader(w, status)
	writeContent(w, r, content)

	return nil
}

// writeContent writes the body, but to a HEAD request, which gets the headers of a GET without its body.
func writeContent(w http.ResponseWriter, r *http.Request, content []byte) {
	if r.Method != http.MethodHead {
		_, _ = w.Write(content)
	}
}

func (a *App) request(r *http.Request, route *Route) (*Request, error) {
	request := &Request{Request: r, route: route, page: data.Page{Number: 1, Size: data.DefaultSize}}
	raw, err := readInput(r, route.rules)
	if err != nil {
		return nil, err
	}

	if route.paginated && reads(r.Method) {
		if request.page, err = readPage(r); err != nil {
			return nil, err
		}
	}

	valid, err := a.validate(r, route, raw)
	if err != nil {
		return nil, err
	}

	if route.input == nil {
		return request, nil
	}

	if request.input, err = bind(route.input, valid); err != nil {
		return nil, err
	}

	return request, nil
}

// validate checks the input against the rules of the route, and answers 422 with the errors of each field.
func (a *App) validate(r *http.Request, route *Route, raw map[string]any) (map[string]any, error) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	validator := validation.Validator{Unique: a.storage.Unique, Exists: a.storage.Exists}
	valid, errs, err := validator.Validate(r.Context(), raw, route.rules, id)
	if err != nil || len(errs) == 0 {
		return valid, err
	}

	invalid := problem.New(http.StatusUnprocessableEntity, "The request is invalid.")
	invalid.Extensions = map[string]any{"errors": errs}

	return nil, invalid
}
