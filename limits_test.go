package orbel_test

import (
	"net/http"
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
func limits() (*orbel.App, error) {
	app, err := orbel.New()
	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		r.Get("/items", func(*orbel.Request) (any, error) { return []string{}, nil }).Returns([]Label{})
		r.Post("/pings", func(*orbel.Request) (any, error) { return orbel.JSON{"name": "pong"}, nil })
		r.Post("/labels", func(*orbel.Request) (any, error) { return orbel.JSON{"id": nil}, nil }).Input(Label{})
		r.Get("/text/{size}", func(r *orbel.Request) (any, error) {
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

func TestAWriteIgnoresThePageOfItsQuery(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Post("/v1/users?page=0", orbel.JSON{"email": "ada@example.com", "name": "Ada"}), http.StatusCreated)
}

func TestAVersionedPathIgnoresAcceptVersion(t *testing.T) {
	want(t, orbeltest.New(t, api).Get("/v1/users", "Accept-Version", "2"), http.StatusOK)
}

func TestAPostWithoutIDHasNoLocation(t *testing.T) {
	client := orbeltest.New(t, limits)

	want(t, client.Post("/v1/pings", nil), http.StatusCreated, header("Location", ""))
	want(t, client.Post("/v1/labels", orbel.JSON{}), http.StatusCreated, header("Location", ""))
}

func TestAPathWithoutGetAllowsNoHead(t *testing.T) {
	want(t, orbeltest.New(t, limits).Request(http.MethodOptions, "/v1/pings", nil), http.StatusNoContent,
		header("Allow", "POST, OPTIONS"))
}

func TestACrossOriginGetIsNotAPreflight(t *testing.T) {
	client := orbeltest.New(t, func() (*orbel.App, error) {
		app, err := api()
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

func TestDebugNeedsAPPDebug(t *testing.T) {
	t.Setenv("APP_ENV", "local")

	if built(t, orbel.New).Debug {
		t.Error("APP_ENV=local without APP_DEBUG runs in debug")
	}
}

func TestTheDocumentShowsOnlyWhatARouteHas(t *testing.T) {
	document := built(t, limits).OpenAPI()
	paths, _ := document["paths"].(orbel.JSON)
	pings, _ := paths["/v1/pings"].(orbel.JSON)
	post, _ := pings["post"].(orbel.JSON)
	responses, _ := post["responses"].(orbel.JSON)

	if _, ok := post["requestBody"]; ok {
		t.Errorf("POST /v1/pings has a request body: %v", post)
	}

	if _, ok := responses["422"]; ok {
		t.Errorf("POST /v1/pings answers 422: %v", responses)
	}

	labels, _ := paths["/v1/labels"].(orbel.JSON)
	schema := jsonAt(t, labels, "post", "requestBody", "content", "application/json", "schema")

	if _, ok := schema["required"]; ok {
		t.Errorf("the schema of POST /v1/labels requires a field: %v", schema)
	}
}

// jsonAt is the object at the keys of a document.
func jsonAt(t *testing.T, document orbel.JSON, keys ...string) orbel.JSON {
	t.Helper()

	for _, key := range keys {
		next, ok := document[key].(orbel.JSON)

		if !ok {
			t.Fatalf("no object at %q in %v", key, document)
		}

		document = next
	}

	return document
}
