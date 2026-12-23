package orbel_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

// Lists is the input of the routes that take arrays.
type Lists struct {
	Tags []string `json:"tags" validate:"max=2"`
	IDs  []int    `json:"ids,omitempty"`
	Name string   `json:"name,omitempty"`
}

// Upload is the form of a file with tags.
type Upload struct {
	File *multipart.FileHeader `json:"file" validate:"required"`
	Tags []string              `json:"tags"`
}

// listing answers the arrays that a query string or a form gave.
var listing = versioned(func(r *orbel.Router, _ *orbel.App) {
	orbel.Get(r, "/lists", func(_ *orbel.Request, in Lists) (Lists, error) { return in, nil }).MCP()
	orbel.Post(r, "/uploads", func(_ *orbel.Request, in Upload) (orbel.JSON, error) {
		return orbel.JSON{"tags": in.Tags}, nil
	})
})

func TestAQueryStringGivesAnArrayAValuePerKey(t *testing.T) {
	client := orbeltest.New(t, listing)

	want(t, client.Get("/v1/lists?tags=a&tags=b,c&ids=1&ids=2&name=x&name=y"), http.StatusOK,
		body("data.tags", []string{"a", "b,c"}), body("data.ids", []int{1, 2}), body("data.name", "x"))
	want(t, client.Get("/v1/lists?tags="), http.StatusOK, body("data.tags", []string{}))
	want(t, client.Get("/v1/lists?ids=1&ids=x"), http.StatusUnprocessableEntity)
	want(t, client.Get("/v1/lists?tags=a&tags=b&tags=c"), http.StatusUnprocessableEntity)
}

// Contact is a filter and a change: an email that may be left out.
type Contact struct {
	Email *string `json:"email" validate:"email"`
}

func TestAnEmptyTextIsAValueInABodyAndNothingInAQueryString(t *testing.T) {
	echo := func(_ *orbel.Request, in Contact) (Contact, error) { return in, nil }
	client := orbeltest.New(t, versioned(func(r *orbel.Router, _ *orbel.App) {
		orbel.Get(r, "/contacts", echo)
		orbel.Patch(r, "/contacts", echo)
	}))

	want(t, client.Get("/v1/contacts?email="), http.StatusOK, body("data", orbel.JSON{"email": nil}))
	want(t, client.Patch("/v1/contacts", orbel.JSON{"email": ""}), http.StatusUnprocessableEntity,
		body("errors.email", []string{"The email field must be a valid email address."}))
}

// taggedUpload is a multipart form with a file and the field tags twice, which orbeltest.Form cannot repeat.
func taggedUpload() (*bytes.Buffer, string) {
	var content bytes.Buffer

	form := multipart.NewWriter(&content)
	_ = form.WriteField("tags", "a")
	_ = form.WriteField("tags", "b")
	part, _ := form.CreateFormFile("file", "notes.txt")
	_, _ = part.Write([]byte("notes"))
	_ = form.Close()

	return &content, form.FormDataContentType()
}

func TestAFormGivesAnArrayAValuePerField(t *testing.T) {
	content, contentType := taggedUpload()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/uploads", content)
	request.Header.Set("Content-Type", contentType)
	recorder := httptest.NewRecorder()
	orbeltest.New(t, listing).App().ServeHTTP(recorder, request)

	if got := recorder.Body.String(); got != `{"data":{"tags":["a","b"]}}` {
		t.Errorf("body = %s, want the tags a and b", got)
	}
}

func TestAToolGivesAnArrayAValuePerElement(t *testing.T) {
	client := orbeltest.New(t, listing)

	want(t, callTool(client, "get_v1_lists", orbel.JSON{"tags": []string{"a", "b"}, "ids": []int{1, 2}, "name": nil}),
		0, body("result.isError", false), body("result.structuredContent.data", orbel.JSON{
			"tags": []string{"a", "b"}, "ids": []int{1, 2},
		}))
	want(t, callTool(client, "get_v1_lists", orbel.JSON{"tags": []any{nil}}), 0,
		body("result.structuredContent.data.tags", []string{}))
	want(t, callTool(client, "get_v1_lists", orbel.JSON{"tags": nil}), 0,
		body("result.structuredContent.data.tags", nil))
	want(t, callTool(client, "get_v1_lists", orbel.JSON{"name": []string{"a", "b"}}), 0,
		body("result.structuredContent.data.name", `["a","b"]`))
	want(t, callTool(client, "get_v1_lists", orbel.JSON{"ids": []any{1, "x"}}), 0, body("result.isError", true),
		body("result.structuredContent.status", 422))
	want(t, client.Post("/mcp", rpc("tools/list", nil)), 0,
		body("result.tools.0.inputSchema.properties.ids", orbel.JSON{"type": "array", "items": orbel.JSON{
			"type": "integer",
		}}))
}
