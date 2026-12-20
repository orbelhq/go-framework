// Package orbeltest sends requests to an Orbel API without a server, for its tests:
//
//	api := orbeltest.New(t, routes.API)
//	res := api.Post("/v1/users", users.CreateParams{Email: "ada@example.com", Name: "Ada"})
//
//	if res.Status != http.StatusCreated {
//		t.Fatalf("POST /v1/users = %d, want 201; body: %s", res.Status, res.Body)
//	}
package orbeltest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	orbel "github.com/orbelhq/go-framework"
)

// Client sends requests to the API of one test.
type Client struct {
	t   testing.TB
	app *orbel.App
}

// New builds the API for the test, with its storage, uploads and cache in temporary folders that are removed after
// the test.
func New(t testing.TB, build func() (*orbel.App, error)) *Client {
	t.Helper()
	t.Setenv("STORAGE_PATH", t.TempDir())
	t.Setenv("UPLOAD_PATH", t.TempDir())
	t.Setenv("CACHE_PATH", t.TempDir())

	app, err := build()

	if err != nil {
		t.Fatalf("cannot build the API: %v", err)
	}

	return &Client{t: t, app: app}
}

// Get sends a GET request; headers come in pairs: api.Get("/users", "Accept-Version", "1").
func (c *Client) Get(path string, headers ...string) *Response {
	return c.Request(http.MethodGet, path, nil, headers...)
}

// Post sends body as JSON.
func (c *Client) Post(path string, body any, headers ...string) *Response {
	return c.Request(http.MethodPost, path, body, headers...)
}

// Put sends body as JSON.
func (c *Client) Put(path string, body any, headers ...string) *Response {
	return c.Request(http.MethodPut, path, body, headers...)
}

// Patch sends body as JSON.
func (c *Client) Patch(path string, body any, headers ...string) *Response {
	return c.Request(http.MethodPatch, path, body, headers...)
}

// PostForm sends a multipart/form-data body: text fields and files.
//
//	api.PostForm("/v1/avatars", orbeltest.Form{"name": "Ada", "avatar": orbeltest.File("ada.png", png)})
func (c *Client) PostForm(path string, form Form, headers ...string) *Response {
	c.t.Helper()

	var body bytes.Buffer

	writer := multipart.NewWriter(&body)

	for _, field := range slices.Sorted(maps.Keys(form)) {
		if err := writeField(writer, field, form[field]); err != nil {
			c.t.Fatalf("cannot write the form: %v", err)
		}
	}

	if err := writer.Close(); err != nil {
		c.t.Fatalf("cannot write the form: %v", err)
	}

	request := httptest.NewRequestWithContext(c.t.Context(), http.MethodPost, path, &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())

	return c.send(request, headers)
}

// Form is the body of PostForm: a string per text field, a File per file.
type Form map[string]any

// FormFile is a file of a Form.
type FormFile struct {
	Name    string
	Content []byte
}

// File returns a file of a Form, named as the client would send it.
func File(name string, content []byte) FormFile {
	return FormFile{Name: name, Content: content}
}

func writeField(writer *multipart.Writer, field string, value any) error {
	file, ok := value.(FormFile)

	if !ok {
		return writer.WriteField(field, fmt.Sprint(value))
	}

	part, err := writer.CreateFormFile(field, file.Name)

	if err == nil {
		_, err = part.Write(file.Content)
	}

	return err
}

// Delete sends a DELETE request.
func (c *Client) Delete(path string, headers ...string) *Response {
	return c.Request(http.MethodDelete, path, nil, headers...)
}

// Request sends any request; a nil body sends none.
func (c *Client) Request(method, path string, body any, headers ...string) *Response {
	c.t.Helper()

	var content io.Reader = http.NoBody

	if body != nil {
		encoded, err := json.Marshal(body)

		if err != nil {
			c.t.Fatalf("cannot encode the body: %v", err)
		}

		content = bytes.NewReader(encoded)
	}

	request := httptest.NewRequestWithContext(c.t.Context(), method, path, content)

	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	return c.send(request, headers)
}

func (c *Client) send(request *http.Request, headers []string) *Response {
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}

	recorder := httptest.NewRecorder()
	c.app.ServeHTTP(recorder, request)

	return &Response{Status: recorder.Code, Header: recorder.Header(), Body: recorder.Body.Bytes(), t: c.t}
}

// Response is the answer of the API: compare its fields with what the test wants, and read its JSON with Decode.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
	t      testing.TB
}

// Decode reads the JSON body into v, as json.Unmarshal does, and fails the test when it cannot:
//
//	var created struct{ Data users.Response }
//	res.Decode(&created)
func (r *Response) Decode(v any) {
	r.t.Helper()

	if err := json.Unmarshal(r.Body, v); err != nil {
		r.t.Fatalf("cannot decode the body into %T: %v; body: %s", v, err, r.Body)
	}
}
