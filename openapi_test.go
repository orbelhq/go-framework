package orbel_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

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

	page := client.Get("/docs")
	want(t, page, http.StatusOK, header("Content-Type", "text/html; charset=utf-8"))
	policy := page.Header.Get("Content-Security-Policy")

	if !strings.Contains(string(page.Body), "<script nonce=") || !strings.Contains(policy, "'nonce-") {
		t.Errorf("Content-Security-Policy = %q", policy)
	}
}
