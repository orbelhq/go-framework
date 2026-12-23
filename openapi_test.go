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
	holdsAll(
		t,
		documentOf(t, built(t, api)),
		`"info":{"title":"Library","version":"1.0.0"}`,
		`"openapi":"3.1.0"`,
		`{"in":"query","name":"sort","required":false,"schema":{"enum":["id","-id","name","-name"],"type":"string"}}`,
		`"parameters":[{"in":"path","name":"id","required":true,"schema":{"type":"integer"}}]`,
		`"requestBody":{"content":{"application/json":{"schema":{"properties":{"email":{"format":"email",`+
			`"type":"string"},"name":{"maxLength":80,"type":"string"}},"required":["email","name"],"type":"object"}}}`,
		`"responses":{"201":{"description":"Created"},"409":{"$ref":"#/components/responses/Problem"},`+
			`"422":{"$ref":"#/components/responses/Problem"},`,
		`"description":"Success, in the data envelope"},"404":{"$ref":"#/components/responses/Problem"},`+
			`"default":{"$ref":"#/components/responses/Problem"}},"summary":"Show a user"`,
		`"204":{"description":"No content"},"404":{"$ref":"#/components/responses/Problem"},`+
			`"409":{"$ref":"#/components/responses/Problem"},"default"`,
		`"404":{"$ref":"#/components/responses/Problem"},"409":{"$ref":"#/components/responses/Problem"},`+
			`"422":{"$ref":"#/components/responses/Problem"},"default":{"$ref":"#/components/responses/Problem"}}}}}}`,
	)
}

func TestDocsAreHiddenOutsideDebug(t *testing.T) {
	want(t, orbeltest.New(t, api).Get("/openapi.json"), http.StatusNotFound)
	want(t, orbeltest.New(t, api).Get("/docs"), http.StatusNotFound)
}

func TestDocsAreServedInDebug(t *testing.T) {
	t.Setenv("APP_DEBUG", "true")
	t.Setenv("APP_ENV", "local")

	client := orbeltest.New(t, api)
	want(t, client.Get("/openapi.json"), http.StatusOK, body("openapi", "3.1.0"), header("Cache-Control", "no-store"))

	for _, file := range []docsFile{
		{path: "/docs", contentType: "text/html; charset=utf-8", holds: `<script src="/docs/docs.js">`},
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
	want(t, res, http.StatusOK, header("Content-Type", file.contentType), header("Content-Security-Policy", policy))

	if !strings.Contains(string(res.Body), file.holds) {
		t.Errorf("GET %s does not hold %s", file.path, file.holds)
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
	holdsAll(
		t,
		documentOf(t, built(t, tools)),
		`"schemas":{"Problem":{"properties":{"detail":{"examples":["The request is invalid."],"type":"string"},`+
			`"errors":{"additionalProperties":{"items":{"type":"string"},"type":"array"},`,
		`"required":["type","title","status"],"type":"object"}}`,
		`"application/problem+json":{"schema":{"$ref":"#/components/schemas/Problem"}}`,
		`{"in":"query","name":"page","required":false,"schema":{"default":1,"minimum":1,"type":"integer"}},`+
			`{"in":"query","name":"per_page","required":false,`+
			`"schema":{"default":20,"maximum":100,"minimum":1,"type":"integer"}}`,
		`"400":{"$ref":"#/components/responses/Problem"}`,
	)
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

func TestTheDocumentGivesTheStatusThatEachRouteAnswers(t *testing.T) {
	document := documentOf(t, built(t, func(cfg orbel.Config) (*orbel.App, error) {
		app, err := orbel.New(cfg)
		if err != nil {
			return nil, err
		}

		app.Version(1, statuses)

		return app, nil
	}))

	holdsAll(t, document, `"responses":{"200":`, `"responses":{"201":`, `"responses":{"204":`)
}

// statuses are a POST that answers a value, one that creates a resource and one that answers nothing.
func statuses(r *orbel.Router, _ *orbel.App) {
	orbel.Post(r, "/sign-in", func(_ *orbel.Request, _ orbel.None) (string, error) { return "token", nil })
	orbel.Post(r, "/users", func(_ *orbel.Request, _ orbel.None) (*orbel.Response, error) {
		return orbel.Created("/v1/users/1", nil), nil
	})
	orbel.Post(r, "/ping", func(_ *orbel.Request, _ orbel.None) (orbel.None, error) { return orbel.None{}, nil })
}
