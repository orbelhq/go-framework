package orbel_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

// check is one expectation on a response: a value of its JSON body or one of its headers.
type check func(t *testing.T, res *orbeltest.Response)

// want fails the test when the response has another status, 0 for any, or fails one of the checks.
func want(t *testing.T, res *orbeltest.Response, status int, checks ...check) {
	t.Helper()

	for _, verify := range append([]check{statusIs(status)}, checks...) {
		verify(t, res)
	}
}

// statusIs checks the status of the response, any status for 0.
func statusIs(status int) check {
	return func(t *testing.T, res *orbeltest.Response) {
		t.Helper()

		if status != 0 && res.Status != status {
			t.Errorf("status = %d, want %d; body: %s", res.Status, status, res.Body)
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

// documented builds an API with the routes as version 1, and gives its OpenAPI document in JSON.
func documented(t *testing.T, routes func(r *orbel.Router, app *orbel.App)) string {
	t.Helper()

	return documentOf(t, built(t, versioned(routes)))
}

// versioned builds an API with the routes as version 1.
func versioned(routes func(r *orbel.Router, app *orbel.App)) func(cfg orbel.Config) (*orbel.App, error) {
	return func(cfg orbel.Config) (*orbel.App, error) {
		app, err := orbel.New(cfg)
		if err != nil {
			return nil, err
		}

		app.Version(1, routes)

		return app, nil
	}
}

// holdsAll fails the test unless the text holds each of the parts.
func holdsAll(t *testing.T, text string, parts ...string) {
	t.Helper()

	missing := slices.DeleteFunc(slices.Clone(parts), func(part string) bool { return strings.Contains(text, part) })
	if len(missing) > 0 {
		t.Errorf("no %q in\n%s", missing, text)
	}
}

// postJSON posts a raw JSON body to the API and records the answer.
func postJSON(t *testing.T, app http.Handler, path, content string) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(content))
	request.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	app.ServeHTTP(recorder, request)

	return recorder
}

// withAda is a client of the API of the tests where Ada is user 1, and the ETag of her.
func withAda(t *testing.T) (*orbeltest.Client, string) {
	t.Helper()

	client := orbeltest.New(t, api)
	want(t, client.Post("/v1/users", CreateParams{Email: "ada@example.com", Name: "Ada"}), http.StatusCreated)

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
	want(t, client.Post("/v1/users", orbel.JSON{"email": "alan@example.com", "name": "Alan"}), http.StatusCreated)

	return client
}

// extended builds the API of build, then changes it.
func extended(
	build func(cfg orbel.Config) (*orbel.App, error), change func(app *orbel.App),
) func(cfg orbel.Config) (*orbel.App, error) {
	return func(cfg orbel.Config) (*orbel.App, error) {
		app, err := build(cfg)
		if err != nil {
			return nil, err
		}

		change(app)

		return app, nil
	}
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

// declaresAndPanics is a test that the declaration panics on the API of the tests.
func declaresAndPanics(declare func(app *orbel.App)) func(t *testing.T) {
	return func(t *testing.T) {
		app := built(t, api)
		panics(t, func() { declare(app) })
	}
}
