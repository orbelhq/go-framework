package orbel_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/orbeltest"
)

// check is one expectation on a response: a value of its JSON body or one of its headers.
type check func(t *testing.T, res *orbeltest.Response)

// want fails the test when the response fails one of the checks.
func want(t *testing.T, res *orbeltest.Response, checks ...check) {
	t.Helper()

	for _, verify := range checks {
		verify(t, res)
	}
}

// status checks the status of the response.
func status(want int) check {
	return func(t *testing.T, res *orbeltest.Response) {
		t.Helper()

		if res.Status != want {
			t.Errorf("status = %d, want %d; body: %s", res.Status, want, res.Body)
		}
	}
}

// body checks the value at a dotted path of the JSON body: "data.0.name", "errors.email".
func body(path string, value any) check {
	return func(t *testing.T, res *orbeltest.Response) {
		t.Helper()

		if got := jsonPath(t, res, path); !reflect.DeepEqual(got, decoded(value)) {
			t.Errorf("%s = %v, want %v", path, got, value)
		}
	}
}

// hasError checks that the 422 refuses the field at this path, whose dots are part of its name.
func hasError(path string) check {
	return func(t *testing.T, res *orbeltest.Response) {
		t.Helper()

		if refused, _ := jsonPath(t, res, "errors").(map[string]any); refused[path] == nil {
			t.Errorf("no error on %s in %s", path, res.Body)
		}
	}
}

// header checks a header of the response.
func header(name, value string) check {
	return func(t *testing.T, res *orbeltest.Response) {
		t.Helper()

		if got := res.Header.Get(name); got != value {
			t.Errorf("header %s = %q, want %q", name, got, value)
		}
	}
}

// values checks every value of a header, in order.
func values(name string, want ...string) check {
	return func(t *testing.T, res *orbeltest.Response) {
		t.Helper()

		if got := res.Header.Values(name); !slices.Equal(got, want) {
			t.Errorf("header %s = %q, want %q", name, got, want)
		}
	}
}

// jsonPath is the value at a dotted path of the JSON body, nil when the path is missing.
func jsonPath(t *testing.T, res *orbeltest.Response, path string) any {
	t.Helper()

	var value any

	res.Decode(&value)

	for key := range strings.SplitSeq(path, ".") {
		value = child(value, key)
	}

	return value
}

// child is the value under a key of a JSON object or at an index of a JSON array, nil when there is none.
func child(node any, key string) any {
	switch node := node.(type) {
	case map[string]any:
		return node[key]
	case []any:
		return element(node, key)
	}

	return nil
}

// element is the value at an index of a JSON array, nil when the key is no index of it.
func element(list []any, key string) any {
	// A negative index turns into a uint beyond any length.
	if index, err := strconv.Atoi(key); err == nil && uint(index) < uint(len(list)) {
		return list[index]
	}

	return nil
}

// decoded gives a value the types of decoded JSON, so that 1 equals 1.0.
func decoded(value any) any {
	encoded, err := json.Marshal(value)
	if err != nil {
		return value
	}

	var result any

	_ = json.Unmarshal(encoded, &result)

	return result
}

// documentOf is the OpenAPI document of the API, in JSON.
func documentOf(t *testing.T, app *orbel.App) string {
	t.Helper()

	encoded, err := json.Marshal(app.OpenAPI())
	if err != nil {
		t.Fatal(err)
	}

	return string(encoded)
}

// documented is the OpenAPI document, in JSON, of an API with the routes as version 1.
func documented(t *testing.T, routes ...orbel.Endpoint) string {
	t.Helper()

	return documentOf(t, built(t, serving(routes...)))
}

// serving is an API with the routes as version 1.
func serving(routes ...orbel.Endpoint) func(app *orbel.App) {
	return func(app *orbel.App) { app.Version(1, routes) }
}

// behind is the API of the declaration behind the middlewares.
func behind(declare func(app *orbel.App), middlewares ...orbel.Middleware) func(app *orbel.App) {
	return func(app *orbel.App) {
		app.Use(middlewares...)
		declare(app)
	}
}

// empty is an API without routes.
func empty(*orbel.App) {}

// built is the API of the declaration, its configuration changed first, for a test that needs no client.
func built(tb testing.TB, declare func(app *orbel.App), changes ...func(cfg *orbel.Config)) *orbel.App {
	tb.Helper()

	return orbeltest.New(tb, declare, changes...).App()
}

// logging logs in text to log.
func logging(log *bytes.Buffer) func(cfg *orbel.Config) {
	return func(cfg *orbel.Config) { cfg.Logger = slog.New(slog.NewTextHandler(log, nil)) }
}

// inDebug puts the API in debug.
func inDebug(cfg *orbel.Config) { cfg.Debug = true }

// refusal is the error of an API whose declaration is wrong, which stops the test when New accepts it.
func refusal(t *testing.T, declare func(app *orbel.App)) string {
	t.Helper()

	app, err := orbel.New(orbeltest.Config(t), declare)
	if err == nil {
		_ = app.Close()

		t.Fatal("New() took the declaration")
	}

	return err.Error()
}

// holdsAll fails the test unless the text holds each of the parts.
func holdsAll(t *testing.T, text string, parts ...string) {
	t.Helper()

	missing := slices.DeleteFunc(slices.Clone(parts), func(part string) bool { return strings.Contains(text, part) })
	if len(missing) > 0 {
		t.Errorf("no %q in\n%s", missing, text)
	}
}

// rawJSON is a POST with this text as its JSON body.
func rawJSON(t *testing.T, path, content string) *http.Request {
	t.Helper()

	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(content))
	request.Header.Set("Content-Type", "application/json")

	return request
}

// bare is a request without a body.
func bare(t *testing.T, method, path string) *http.Request {
	t.Helper()

	return httptest.NewRequestWithContext(t.Context(), method, path, nil)
}

// withAda is a client of the API of the tests where Ada is user 1, and the ETag of her.
func withAda(t *testing.T) (*orbeltest.Client, string) {
	t.Helper()

	client := orbeltest.New(t, api)
	want(t, client.Post("/v1/users", CreateParams{Email: "ada@example.com", Name: "Ada"}), status(http.StatusCreated))

	return client, client.Get("/v1/users/1").Header.Get("ETag")
}

// emptyBody checks that the response has no body.
func emptyBody(t *testing.T, res *orbeltest.Response) {
	t.Helper()

	if len(res.Body) != 0 {
		t.Errorf("body = %q, want none", res.Body)
	}
}

// withAdaAndAlan is a client of the API of the tests where Ada is user 1 and Alan user 2.
func withAdaAndAlan(t *testing.T) *orbeltest.Client {
	t.Helper()

	client, _ := withAda(t)
	want(t, client.Post("/v1/users", CreateParams{Email: "alan@example.com", Name: "Alan"}), status(http.StatusCreated))

	return client
}

// panics fails the test unless the call panics.
func panics(t *testing.T, call func()) {
	t.Helper()

	defer mustRecover(t)

	call()
}

// mustRecover fails the test unless the function that defers it panics.
func mustRecover(t *testing.T) {
	t.Helper()

	if recover() == nil {
		t.Error("the call did not panic")
	}
}
