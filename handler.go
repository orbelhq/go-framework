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
		writeJSON(w, r, http.StatusOK, map[string]any{"data": map[string]string{"status": "ok"}})

		return
	}

	if a.serveDocs(w, r) {
		return
	}

	a.chain.ServeHTTP(w, r)
}

// route answers with the route that matches the path and the method.
func (a *App) route(w http.ResponseWriter, r *http.Request) {
	if a.serveMCP(w, r) {
		return
	}

	route, params, err := a.match(w, r.Method, resolveVersion(r))

	if route == nil {
		if err != nil {
			a.writeError(w, r, err)
		}

		return
	}

	a.wrap(route, params).ServeHTTP(w, r)
}

// wrap is the route served inside its own middlewares.
func (a *App) wrap(route *Route, params map[string]string) http.Handler {
	var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := a.serve(w, r, route, params); err != nil {
			a.writeError(w, r, err)
		}
	})

	for _, middleware := range slices.Backward(route.middlewares) {
		handler = middleware(handler)
	}

	return handler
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

// match finds the route, or answers OPTIONS itself (204 with Allow), or returns the 404 or 405 error.
func (a *App) match(w http.ResponseWriter, method, path string) (*Route, map[string]string, error) {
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

	return nil, nil, unmatched(w, method, path, onPath)
}

// unmatched answers OPTIONS on a known path, or returns the 404 or 405 error. onPath are the routes of the path.
func unmatched(w http.ResponseWriter, method, path string, onPath []*Route) error {
	if len(onPath) == 0 {
		return problem.Newf(http.StatusNotFound, "No route matches %q.", path)
	}

	allow := strings.Join(allowedMethods(onPath), ", ")

	if method == http.MethodOptions {
		w.Header().Set("Allow", allow)
		w.WriteHeader(http.StatusNoContent)

		return nil
	}

	err := problem.Newf(http.StatusMethodNotAllowed, "Method %s is not allowed on %q.", method, path)
	err.Headers = map[string]string{"Allow": allow}

	return err
}

// serve validates the input, calls the handler and writes its result.
func (a *App) serve(w http.ResponseWriter, r *http.Request, route *Route, params map[string]string) error {
	a.announceDeprecation(w.Header(), route.Version)

	for name, value := range params {
		r.SetPathValue(name, value)
	}

	defer removeFiles(r)

	request, err := a.prepare(w, r, route)
	if err != nil {
		return err
	}

	result, err := route.handler(request)
	if err != nil {
		return err
	}

	write(w, r, route.path(params), result)

	return nil
}

// prepare checks the session, the input and the If-Match of the request, then gives it to the handler.
func (a *App) prepare(w http.ResponseWriter, r *http.Request, route *Route) (*Request, error) {
	session, err := a.authenticate(r, route)
	if err != nil {
		return nil, err
	}

	request, err := a.request(r, route)
	if err != nil {
		return nil, err
	}

	request.session, request.writer = session, w

	return request, a.precondition(w, r)
}

// write answers 204 for nil, 201 with the Location of what a POST created, 200 otherwise. A GET answers with the
// ETag of its body, and 304 without a body when If-None-Match already names it.
func write(w http.ResponseWriter, r *http.Request, path string, result any) {
	if result == nil {
		w.WriteHeader(http.StatusNoContent)

		return
	}

	content, err := json.Marshal(body(result))
	if err != nil {
		http.Error(w, unencodable, http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	gzip := gzipFor(w.Header(), r, len(content))

	if notModified(w, r, entityTag(content), gzip) {
		return
	}

	if gzip {
		content = compress(w.Header(), content)
	}

	w.WriteHeader(status(r.Method, w.Header(), path, result))

	if r.Method != http.MethodHead {
		_, _ = w.Write(content)
	}
}

// status is 201 for a POST, with the Location of what it created, and 200 otherwise.
func status(method string, header http.Header, path string, result any) int {
	if method != http.MethodPost {
		return http.StatusOK
	}

	if url := location(path, result); url != "" {
		header.Set("Location", url)
	}

	return http.StatusCreated
}

func (a *App) request(r *http.Request, route *Route) (*Request, error) {
	request := &Request{Request: r, page: data.Page{Number: 1, Size: data.DefaultSize}}
	raw, err := readInput(r, route.rules)
	if err != nil {
		return nil, err
	}

	if reads(r.Method) {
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
