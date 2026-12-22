package orbel_test

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

// Label is the input of POST /v1/labels: no field is required.
type Label struct {
	Name string `json:"name,omitempty"`
}

// limits is an API whose routes sit at the edges: a POST without input, a body of a chosen size, an example list
// that is empty.
func limits(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		orbel.Get(r, "/items", func(*orbel.Request, orbel.None) (any, error) { return []string{}, nil }).Returns([]Label{})
		orbel.Post(r, "/pings", func(*orbel.Request, orbel.None) (any, error) { return orbel.JSON{"name": "pong"}, nil })
		orbel.Post(r, "/labels", func(_ *orbel.Request, _ Label) (any, error) { return orbel.JSON{"id": nil}, nil })
		orbel.Post(r, "/notes", func(_ *orbel.Request, _ Label) (any, error) { return orbel.JSON{}, nil }).MaxBody(200_000)
		orbel.Get(r, "/text/{size}", func(r *orbel.Request, _ orbel.None) (any, error) {
			return strings.Repeat("a", r.Int("size")), nil
		})
	})

	return app, nil
}

func TestAPageTakesTheLargestSizeAndNumber(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/v1/users?per_page=100"), http.StatusOK, body("meta.per_page", 100))
	want(t, client.Get("/v1/users?per_page=1&page=9223372036854775807"), http.StatusOK, body("data", []any{}))
	want(t, client.Get("/v1/users?per_page=2&page=9223372036854775807"), http.StatusBadRequest)
}

func TestAPageThatIsNotAWholeNumberAnswers400(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/v1/users?page=two"), http.StatusBadRequest)
	want(t, client.Get("/v1/users?page=99999999999999999999"), http.StatusBadRequest)
}

func TestAWriteIgnoresThePageOfItsQuery(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Post("/v1/users?page=0", orbel.JSON{"email": "ada@example.com", "name": "Ada"}), http.StatusCreated)
}

func TestAVersionedPathIgnoresAcceptVersion(t *testing.T) {
	want(t, orbeltest.New(t, api).Get("/v1/users", "Accept-Version", "2"), http.StatusOK)
}

func TestAPostThatReturnsAValueAnswers200WithoutLocation(t *testing.T) {
	client := orbeltest.New(t, limits)

	want(t, client.Post("/v1/pings", nil), http.StatusOK, header("Location", ""))
	want(t, client.Post("/v1/labels", orbel.JSON{}), http.StatusOK, header("Location", ""))
}

func TestAPathWithoutGetAllowsNoHead(t *testing.T) {
	want(t, orbeltest.New(t, limits).Request(http.MethodOptions, "/v1/pings", nil), http.StatusNoContent,
		header("Allow", "POST, OPTIONS"))
}

func TestACrossOriginGetIsNotAPreflight(t *testing.T) {
	client := orbeltest.New(t, func(cfg orbel.Config) (*orbel.App, error) {
		app, err := api(cfg)
		if err != nil {
			return nil, err
		}

		app.Use(orbel.CORS("https://shop.example"))

		return app, nil
	})

	want(t, client.Get("/v1/users", "Origin", "https://shop.example", "Access-Control-Request-Method", "GET"),
		http.StatusOK, body("data", []any{}))
}

func TestABodyOfOneKilobyteIsGzipped(t *testing.T) {
	client := orbeltest.New(t, limits)
	plain := len(client.Get("/v1/text/0").Body)
	size := strconv.Itoa(1024 - plain)

	if got := len(client.Get("/v1/text/" + size).Body); got != 1024 {
		t.Fatalf("the body is %d bytes, want 1024", got)
	}

	want(t, client.Get("/v1/text/"+size, "Accept-Encoding", "gzip"), http.StatusOK, header("Content-Encoding", "gzip"))
}

func TestTheDocumentShowsOnlyWhatARouteHas(t *testing.T) {
	document := built(t, limits).OpenAPI()
	ping := jsonAt(t, document, "paths", "/v1/pings", "post")
	label := jsonAt(t, document, "paths", "/v1/labels", "post", "requestBody", "content", "application/json", "schema")

	// POST /v1/pings has no body and never answers 422; the schema of POST /v1/labels requires no field.
	got := []bool{has(ping, "requestBody"), has(jsonAt(t, ping, "responses"), "422"), has(label, "required")}
	if !slices.Equal(got, []bool{false, false, false}) {
		t.Errorf("request body, 422, required = %v, want none: %v %v", got, ping, label)
	}
}

// jsonAt is the object at the keys of a document.
func jsonAt(t *testing.T, document orbel.JSON, keys ...string) orbel.JSON {
	t.Helper()

	for _, key := range keys {
		document = objectAt(t, document, key)
	}

	return document
}

// objectAt is the object at a key of a document, which stops the test when there is none.
func objectAt(t *testing.T, document orbel.JSON, key string) orbel.JSON {
	t.Helper()

	object, found := document[key].(orbel.JSON)
	if !found {
		t.Fatalf("no object at %q in %v", key, document)
	}

	return object
}

// has tells whether the object has the key.
func has(object orbel.JSON, key string) bool {
	_, found := object[key]

	return found
}

func TestAJSONBodyHas128KiBUnlessItsRouteTakesMore(t *testing.T) {
	client := orbeltest.New(t, limits)
	large := orbel.JSON{"name": strings.Repeat("a", 128<<10)}

	want(t, client.Post("/v1/labels", large), http.StatusRequestEntityTooLarge)
	want(t, client.Post("/v1/notes", large), http.StatusOK)
	want(t, client.Post("/v1/notes", orbel.JSON{"name": strings.Repeat("a", 200_000)}), http.StatusRequestEntityTooLarge,
		body("detail", "The request body is larger than 200000 bytes."))
}

// nested is a value inside that many arrays, next to a text full of brackets and escaped quotes.
func nested(levels int) []any {
	value := []any{`{[\"{[` + strings.Repeat("[", 40)}

	for range levels - 1 {
		value = []any{value}
	}

	return value
}

func TestAJSONBodyNests32Levels(t *testing.T) {
	client := orbeltest.New(t, limits)
	detail := body("detail", "The request body nests more than 32 arrays or objects.")

	want(t, client.Post("/v1/pings", orbel.JSON{"deep": nested(31)}), http.StatusOK)
	want(t, client.Post("/v1/pings", orbel.JSON{"deep": nested(32)}), http.StatusBadRequest, detail)
}
