package orbel

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/problem"
	"github.com/orbelhq/go-framework/validation"
)

var versionPrefix = regexp.MustCompile(`^/v[0-9]+(/|$)`)

// maxBody is the largest body read, 1 MB.
const maxBody = 1 << 20

// ServeHTTP answers a request with an X-Request-Id: GET /health, then the middlewares and the route that matches
// the path and the method.
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r = identify(w, r)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	a.logRequest(w, r, a.dispatch)
}

func (a *App) dispatch(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/health" && (r.Method == "GET" || r.Method == "HEAD") {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, "application/json", map[string]any{"data": map[string]string{"status": "ok"}})

		return
	}

	if a.serveDocs(w, r) {
		return
	}

	a.chain.ServeHTTP(w, r)
}

// route answers with the route that matches the path and the method.
func (a *App) route(w http.ResponseWriter, r *http.Request) {
	route, params, err := a.match(w, r.Method, resolveVersion(r))

	if route == nil {
		if err != nil {
			a.writeError(w, r, err)
		}

		return
	}

	if err := a.serve(w, r, route, params); err != nil {
		a.writeError(w, r, err)
	}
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
	lookup := map[string]string{"HEAD": "GET"}[method]

	var same []*Route

	for _, route := range a.routes {
		params, ok := route.match(segments)

		if ok && (route.Method == method || route.Method == lookup) {
			return route, params, nil
		}

		if ok {
			same = append(same, route)
		}
	}

	return nil, nil, unmatched(w, method, path, same)
}

// unmatched answers OPTIONS on a known path, or returns the 404 or 405 error.
func unmatched(w http.ResponseWriter, method, path string, same []*Route) error {
	if len(same) == 0 {
		return problem.Newf(http.StatusNotFound, "No route matches %q.", path)
	}

	allow := strings.Join(allowed(same), ", ")

	if method == "OPTIONS" {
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

	session, err := a.authenticate(r, route)

	if err != nil {
		return err
	}

	request, err := a.request(r, route)

	if err != nil {
		return err
	}

	request.session = session

	result, err := route.handler(request)

	if err == nil {
		write(w, r.Method, route.path(params), result)
	}

	return err
}

// write answers 204 for nil, 201 with the Location of what a POST created, 200 otherwise.
func write(w http.ResponseWriter, method, path string, result any) {
	if result == nil {
		w.WriteHeader(http.StatusNoContent)

		return
	}

	status := http.StatusOK

	if method == "POST" {
		status = http.StatusCreated

		if url := location(path, result); url != "" {
			w.Header().Set("Location", url)
		}
	}

	if method == "HEAD" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)

		return
	}

	writeJSON(w, status, "application/json", body(result))
}

func (a *App) request(r *http.Request, route *Route) (*Request, error) {
	request := &Request{Request: r, page: data.Page{Number: 1, Size: data.DefaultSize}}
	raw, err := readInput(r, route.rules)

	if err == nil && (r.Method == "GET" || r.Method == "HEAD") {
		request.page, err = readPage(r)
	}

	if err != nil {
		return nil, err
	}

	id, _ := strconv.Atoi(r.PathValue("id"))
	validator := validation.Validator{Unique: a.Storage.Unique}
	valid, errs, err := validator.Validate(raw, route.rules, id)

	if err != nil {
		return nil, err
	}

	if len(errs) > 0 {
		invalid := problem.New(http.StatusUnprocessableEntity, "The request is invalid.")
		invalid.Extensions = map[string]any{"errors": errs}

		return nil, invalid
	}

	request.input = valid

	return request, nil
}

// readInput reads the query string of a GET or HEAD, the JSON body otherwise.
func readInput(r *http.Request, rules Rules) (map[string]any, error) {
	if r.Method == "GET" || r.Method == "HEAD" {
		return validation.Query(r.URL.Query(), rules), nil
	}

	content, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, maxBody))

	if err != nil {
		return nil, problem.New(http.StatusRequestEntityTooLarge, "The request body is larger than 1 MB.")
	}

	if strings.TrimSpace(string(content)) == "" {
		return map[string]any{}, nil
	}

	if media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); !strings.HasSuffix(media, "json") {
		return nil, problem.New(http.StatusUnsupportedMediaType, "Send the body as application/json.")
	}

	return decode(content)
}

func decode(content []byte) (map[string]any, error) {
	var input map[string]any

	if err := json.Unmarshal(content, &input); err != nil {
		var syntax *json.SyntaxError

		if errors.As(err, &syntax) {
			return nil, problem.New(http.StatusBadRequest, "The request body is not valid JSON.")
		}

		return nil, problem.New(http.StatusBadRequest, "The request body must be a JSON object.")
	}

	return input, nil
}

func readPage(r *http.Request) (data.Page, error) {
	number, numberErr := positive(r.URL.Query().Get("page"), 1)
	size, sizeErr := positive(r.URL.Query().Get("per_page"), data.DefaultSize)

	if numberErr != nil || sizeErr != nil || size > data.MaxSize {
		detail := fmt.Sprintf("Use page >= 1 and per_page between 1 and %d.", data.MaxSize)

		return data.Page{}, problem.New(http.StatusBadRequest, detail)
	}

	return data.Page{Number: number, Size: size}, nil
}

func positive(value string, fallback int) (int, error) {
	if value == "" {
		return fallback, nil
	}

	number, err := strconv.Atoi(value)

	if err == nil && number < 1 {
		err = errors.New("not positive")
	}

	return number, err
}
