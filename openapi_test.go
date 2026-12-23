package orbel_test

import (
	"mime/multipart"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/nullable"
	"github.com/orbelhq/go-framework/v2/orbeltest"
	"github.com/orbelhq/go-framework/v2/store"
)

func TestTheOpenAPIDocumentDescribesTheRoutes(t *testing.T) {
	document := documentOf(t, built(t, api, func(cfg *orbel.Config) { cfg.Name = "Library" }))

	holdsAll(t, document,
		`"info":{"title":"Library","version":"1.0.0"}`, `"openapi":"3.1.0"`, `"operationId":"get_v1_users_id"`,
		`{"in":"query","name":"sort","required":false,"schema":{"enum":["id","-id","name","-name"],"type":"string"}}`,
		`"parameters":[{"in":"path","name":"id","required":true,"schema":{"minimum":0,"type":"integer"}}]`,
		`"requestBody":{"content":{"application/json":{"schema":{"properties":{"email":{"format":"email",`+
			`"type":"string"},"name":{"maxLength":80,"type":"string"}},"required":["email","name"],"type":"object"}}}`,
		`"summary":"Show a user"`, `"/v1/users/{id}":`,
		`"204":{"description":"No Content"},"404":{"$ref":"#/components/responses/Problem"},`+
			`"412":{"$ref":"#/components/responses/Problem"}`,
	)
}

func TestTheDocumentDescribesTheHeadersOfARoute(t *testing.T) {
	create := orbel.Post("/orders", answering(orbel.Created[Purchase]{})).Header("X-Quota", "What is left.").
		Header("ETag", "The version of the order.")
	document := documented(t, create, orbel.Post("/pay", answering(Purchase{})).RequirePrecondition())

	holdsAll(t, document,
		`"headers":{"ETag":{"description":"The version of the order.","schema":{"type":"string"}},`+
			`"Location":{"description":"The path of what was created.","schema":{"type":"string"}},`+
			`"X-Quota":{"description":"What is left.","schema":{"type":"string"}}}`,
		`"in":"header","name":"If-Match","required":true,"schema":{"type":"string"}`,
		`"428":{"$ref":"#/components/responses/Problem"}`,
	)
}

func TestTheDocumentGivesAnActionTheETagOfAVersionedResponse(t *testing.T) {
	tag := `"ETag":{"description":"The version, for If-Match and If-None-Match."`

	holdsAll(t, documented(t, orbel.Post("/pay", answering(Purchase{}))), tag)

	for _, route := range []*orbel.Route{
		orbel.Post("/greet", answering(User{})), orbel.Delete("/orders", answering(Purchase{})),
		orbel.Post("/exports", answering(orbel.Accepted[Purchase]{})),
	} {
		if strings.Contains(documented(t, route), tag) {
			t.Errorf("%s has an ETag in the document", route)
		}
	}
}

func TestTheDocumentDescribesProblemsPagesAndSessions(t *testing.T) {
	holdsAll(t, documentOf(t, built(t, withSessions)), `"security":[{"Session":[]}]`,
		`"Session":{"scheme":"bearer","type":"http"}`)
	holdsAll(t, documentOf(t, built(t, tools)),
		`"schemas":{"PageMeta":{"properties":{"last_page":{"type":"integer"}`,
		`"meta":{"$ref":"#/components/schemas/PageMeta"}`,
		`"Problem":{"properties":{"detail":{"examples":["The request is invalid."],"type":"string"},`+
			`"errors":{"additionalProperties":{"items":{"type":"string"},"type":"array"},`,
		`"required":["type","title","status"],"type":"object"}}`,
		`"application/problem+json":{"schema":{"$ref":"#/components/schemas/Problem"}}`,
		`{"in":"query","name":"page","required":false,"schema":{"default":1,"maximum":1000000000,"minimum":1,`+
			`"type":"integer"}},`+
			`{"in":"query","name":"per_page","required":false,`+
			`"schema":{"default":20,"maximum":100,"minimum":1,"type":"integer"}}`,
		`"400":{"$ref":"#/components/responses/Problem"}`,
	)
}

func TestDocsAreHiddenOutsideDebug(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/openapi.json"), status(http.StatusNotFound))
	want(t, client.Get("/docs"), status(http.StatusNotFound))
}

func TestDocsAreServedInDebug(t *testing.T) {
	client := orbeltest.New(t, api, inDebug)
	want(t, client.Get("/openapi.json"), status(http.StatusOK), body("openapi", "3.1.0"),
		header("Cache-Control", "no-store"))

	for _, file := range []docsFile{
		{path: "/docs", contentType: "text/html; charset=utf-8", holds: `<script src="/docs/docs.js">`},
		{path: "/docs/", contentType: "text/html; charset=utf-8", holds: `<script src="/docs/docs.js">`},
		{path: "/docs/docs.css", contentType: "text/css; charset=utf-8", holds: ":root"},
		{path: "/docs/docs.js", contentType: "text/javascript; charset=utf-8", holds: "/openapi.json"},
	} {
		file.served(t, client)
	}
}

// docsFile is a file of the docs page: its path, its type and a part of its content.
type docsFile struct{ path, contentType, holds string }

// served fails the test unless the client gets the file, of its type, under the policy of the docs.
func (file docsFile) served(t *testing.T, client *orbeltest.Client) {
	t.Helper()

	policy := "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'"
	res := client.Get(file.path)
	want(t, res, status(http.StatusOK), header("Content-Type", file.contentType),
		header("Content-Security-Policy", policy))
	holdsAll(t, string(res.Body), file.holds)
}

func TestTheDocumentGivesTheStatusThatEachRouteAnswers(t *testing.T) {
	document := built(t, serving(
		orbel.Post("/sign-in", answering("token")),
		orbel.Post("/notes", answering(orbel.Created[Note]{})),
		orbel.Post("/ping", answering(orbel.None{})),
		orbel.Post("/logout", answering(orbel.Response[orbel.None]{})),
		orbel.Post("/jobs", answering(orbel.Response[Note]{Status: http.StatusAccepted})),
	)).OpenAPI()

	for path, status := range map[string]string{
		"/v1/sign-in": "200", "/v1/notes": "201", "/v1/ping": "204", "/v1/logout": "204", "/v1/jobs": "200",
	} {
		jsonAt(t, document, "paths", path, "post", "responses", status)
	}
}

func TestTheDocumentShowsOnlyWhatARouteHas(t *testing.T) {
	document := built(t, sized).OpenAPI()
	ping := jsonAt(t, document, "paths", "/v1/pings", "post")
	label := jsonAt(t, document, "paths", "/v1/labels", "post", "requestBody", "content", "application/json", "schema")

	// POST /v1/pings has no body and never answers 422; the schema of POST /v1/labels requires no field.
	got := []bool{has(ping, "requestBody"), has(jsonAt(t, ping, "responses"), "422"), has(label, "required")}
	if !slices.Equal(got, []bool{false, false, false}) {
		t.Errorf("request body, 422, required = %v, want none: %v %v", got, ping, label)
	}
}

// jsonAt is the object at the keys of a document, which stops the test when there is none.
func jsonAt(t *testing.T, document orbel.JSON, keys ...string) orbel.JSON {
	t.Helper()

	for _, key := range keys {
		object, found := document[key].(orbel.JSON)
		if !found {
			t.Fatalf("no object at %q in %v", key, document)
		}

		document = object
	}

	return document
}

// has tells whether the object has the key.
func has(object orbel.JSON, key string) bool {
	_, found := object[key]

	return found
}

// Meeting is an input with a type of each kind.
type Meeting struct {
	At    string                 `json:"at"    validate:"required,datetime"`
	Text  nullable.Value[string] `json:"text"  validate:"max=200"`
	Cover *multipart.FileHeader  `json:"cover" validate:"image,max=1"`
}

func TestTheSchemaOfAnInputComesFromItsRules(t *testing.T) {
	holdsAll(t, documented(t, orbel.Post("/meetings", func(*orbel.Request, Meeting) (orbel.None, error) {
		return orbel.None{}, nil
	})),
		`"at":{"format":"date-time","type":"string"}`,
		`"text":{"maxLength":200,"type":["string","null"]}`,
		`"multipart/form-data":{"schema":{"properties":{`,
		`"cover":{"description":"At most 1 KB","format":"binary","type":"string"}`,
	)
}

// Event is a response with a field of each type.
type Event struct {
	Base

	Title    string                 `json:"title"`
	Price    float64                `json:"price"`
	Seat     *int                   `json:"seat"`
	Note     nullable.Value[string] `json:"note,omitzero"`
	Tags     []string               `json:"tags"`
	Counts   map[string]int         `json:"counts,omitempty"`
	At       time.Time              `json:"at"`
	Cover    []byte                 `json:"cover,omitempty"`
	Next     *Event                 `json:"next,omitempty"`
	Any      any                    `json:"any,omitempty"`
	Level    Level                  `json:"level,omitempty"`
	Hidden   string                 `json:"-"`
	internal int
}

// Base is embedded in Event: its fields are those of Event.
type Base struct {
	ID int `json:"id"`
}

// Level writes itself as a text.
type Level int

// MarshalText writes the level.
func (Level) MarshalText() ([]byte, error) { return []byte("high"), nil }

func TestTheSchemaOfAResponseComesFromItsTypes(t *testing.T) {
	document := documented(t, orbel.Get("/events", answering(store.Page[Event]{Entries: []Event{{internal: 1}}})))

	holdsAll(t, document,
		`"at":{"format":"date-time","type":"string"}`,
		`"counts":{"additionalProperties":{"type":"integer"},"type":"object"}`,
		`"cover":{"contentEncoding":"base64","type":"string"}`,
		`"id":{"type":"integer"}`, `"next":{}`, `"any":{}`, `"level":{"type":"string"}`,
		`"note":{"type":["string","null"]}`,
		`"price":{"type":"number"}`,
		`"seat":{"type":["integer","null"]}`,
		`"tags":{"items":{"type":"string"},"type":"array"}`,
		`"required":["id","title","price","seat","tags","at"]`,
	)

	if strings.Contains(document, "internal") || strings.Contains(document, "Hidden") {
		t.Errorf("the document shows a field that JSON does not write: %s", document)
	}
}
