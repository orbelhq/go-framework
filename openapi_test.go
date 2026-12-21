package orbel_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func TestTheOpenAPIDocumentDescribesTheRoutes(t *testing.T) {
	t.Setenv("APP_NAME", "Library")

	encoded, err := json.Marshal(built(t, api).OpenAPI())
	if err != nil {
		t.Fatal(err)
	}

	document := string(encoded)

	for _, want := range []string{
		`"info":{"title":"Library","version":"1.0.0"}`,
		`"openapi":"3.1.0"`,
		`{"in":"query","name":"sort","required":false,"schema":{"enum":["id","-id","name","-name"],"type":"string"}}`,
		`"parameters":[{"in":"path","name":"id","required":true,"schema":{"type":"integer"}}]`,
		`"requestBody":{"content":{"application/json":{"schema":{"properties":{"email":{"format":"email",` +
			`"type":"string"},"name":{"maxLength":80,"type":"string"}},"required":["email","name"],"type":"object"}}}`,
		`"responses":{"201":{"description":"Created"},"422":{"$ref":"#/components/responses/Problem"},`,
		`"summary":"Show a user"`,
		`"204":{"description":"No content"},"404":{"$ref":"#/components/responses/Problem"}`,
	} {
		if !strings.Contains(document, want) {
			t.Errorf("the document has no %s\n%s", want, document)
		}
	}
}

func TestDocsAreServedInDebugOnly(t *testing.T) {
	want(t, orbeltest.New(t, api).Get("/openapi.json"), http.StatusNotFound)
	want(t, orbeltest.New(t, api).Get("/docs"), http.StatusNotFound)

	t.Setenv("APP_DEBUG", "true")
	t.Setenv("APP_ENV", "local")

	client := orbeltest.New(t, api)
	want(t, client.Get("/openapi.json"), http.StatusOK, body("openapi", "3.1.0"), header("Cache-Control", "no-store"))

	policy := "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'"

	for _, file := range []struct{ path, contentType, holds string }{
		{path: "/docs", contentType: "text/html; charset=utf-8", holds: `<script src="/docs/docs.js">`},
		{path: "/docs/docs.css", contentType: "text/css; charset=utf-8", holds: ":root"},
		{path: "/docs/docs.js", contentType: "text/javascript; charset=utf-8", holds: "/openapi.json"},
	} {
		res := client.Get(file.path)
		want(t, res, http.StatusOK, header("Content-Type", file.contentType), header("Content-Security-Policy", policy))

		if !strings.Contains(string(res.Body), file.holds) {
			t.Errorf("GET %s does not hold %s", file.path, file.holds)
		}
	}
}

// Note is the input of PATCH /v1/notes/{id}: a text that may be cleared with null.
type Note struct {
	Text *string `json:"text" validate:"nullable,max=200"`
}

func TestANullableFieldAcceptsNullInTheDocument(t *testing.T) {
	app := built(t, orbel.New)
	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		orbel.Patch(r, "/notes/{id}", func(_ *orbel.Request, _ Note) (any, error) { return nil, nil })
	})
	encoded, err := json.Marshal(app.OpenAPI())
	if err != nil {
		t.Fatal(err)
	}

	if want := `"text":{"maxLength":200,"type":["string","null"]}`; !strings.Contains(string(encoded), want) {
		t.Errorf("the document has no %s\n%s", want, encoded)
	}
}

func TestTheDocumentDescribesProblemsAndPages(t *testing.T) {
	encoded, err := json.Marshal(built(t, tools).OpenAPI())
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		`"schemas":{"Problem":{"properties":{"detail":{"examples":["The request is invalid."],"type":"string"},` +
			`"errors":{"additionalProperties":{"items":{"type":"string"},"type":"array"},`,
		`"required":["type","title","status"],"type":"object"}}`,
		`"application/problem+json":{"schema":{"$ref":"#/components/schemas/Problem"}}`,
		`{"in":"query","name":"page","required":false,"schema":{"default":1,"minimum":1,"type":"integer"}},` +
			`{"in":"query","name":"per_page","required":false,` +
			`"schema":{"default":20,"maximum":100,"minimum":1,"type":"integer"}}`,
		`"400":{"$ref":"#/components/responses/Problem"}`,
	} {
		if !strings.Contains(string(encoded), want) {
			t.Errorf("the document has no %s\n%s", want, encoded)
		}
	}
}

func TestADateTimeIsADateTimeInTheDocument(t *testing.T) {
	type Meeting struct {
		At string `json:"at" validate:"required,datetime"`
	}

	app := built(t, orbel.New)
	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		orbel.Post(r, "/meetings", func(_ *orbel.Request, _ Meeting) (any, error) { return nil, nil })
	})
	encoded, _ := json.Marshal(app.OpenAPI())

	if want := `"at":{"format":"date-time","type":"string"}`; !strings.Contains(string(encoded), want) {
		t.Errorf("the document has no %s\n%s", want, encoded)
	}
}
