package orbel_test

import (
	"encoding/json"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
)

func TestReturnsDocumentsTheResponse(t *testing.T) {
	ada := newResponse(User{ID: 1, Email: "ada@example.com", Name: "Ada"})
	app := built(t, orbel.New)
	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		r.Get("/users/{id}", nil).Returns(ada)
		r.Get("/users", nil).Paginated().Returns([]UserResponse{ada})
		r.Post("/scores", nil).Returns(orbel.JSON{"score": 9.5, "tags": []string{}, "best": true, "note": nil})
		r.Get("/broken", nil).Returns(func() {})
	})

	encoded, _ := json.Marshal(app.OpenAPI())
	document := string(encoded)

	for _, want := range []string{
		`"200":{"content":{"application/json":{"schema":{"properties":{"data":{"examples":[{"email":"ada@example.com",` +
			`"id":1,"name":"Ada"}],"properties":{"email":{"type":"string"},"id":{"type":"integer"},` +
			`"name":{"type":"string"}},"type":"object"}},"type":"object"}}}`,
		`"data":{"items":{"examples":[{"email":"ada@example.com","id":1,"name":"Ada"}]`,
		`"meta":{"properties":{"last_page":{"type":"integer"},"page":{"type":"integer"},"per_page":{"type":"integer"},` +
			`"total":{"type":"integer"}},"type":"object"}`,
		`"best":{"type":"boolean"},"note":{"type":"null"},"score":{"type":"number"},"tags":{"type":"array"}`,
		`"/v1/broken":{"get":{"responses":{"200":{"description":"Success, in the data envelope"}`,
	} {
		if !strings.Contains(document, want) {
			t.Errorf("the document has no %s\n%s", want, document)
		}
	}
}
