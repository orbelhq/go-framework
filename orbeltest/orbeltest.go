// Package orbeltest sends requests to an Orbel API without a server and checks the responses:
//
//	api := orbeltest.New(t, routes.API)
//	api.Post("/v1/users", orbel.JSON{"name": "Ada"}).AssertCreated().AssertJSONPath("data.name", "Ada")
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
	"reflect"
	"slices"
	"strconv"
	"strings"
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

	return &Response{t: c.t, Recorder: recorder}
}

// Response is the answer of the API, with assertions that can be chained.
type Response struct {
	t        testing.TB
	Recorder *httptest.ResponseRecorder
}

// AssertStatus fails the test when the status is not the expected one.
func (r *Response) AssertStatus(status int) *Response {
	r.t.Helper()

	if r.Recorder.Code != status {
		r.t.Errorf("status = %d, want %d; body: %s", r.Recorder.Code, status, r.Recorder.Body.String())
	}

	return r
}

// AssertOK checks the status 200.
func (r *Response) AssertOK() *Response {
	r.t.Helper()

	return r.AssertStatus(http.StatusOK)
}

// AssertCreated checks the status 201.
func (r *Response) AssertCreated() *Response {
	r.t.Helper()

	return r.AssertStatus(http.StatusCreated)
}

// AssertNoContent checks the status 204.
func (r *Response) AssertNoContent() *Response {
	r.t.Helper()

	return r.AssertStatus(http.StatusNoContent)
}

// AssertNotFound checks the status 404.
func (r *Response) AssertNotFound() *Response {
	r.t.Helper()

	return r.AssertStatus(http.StatusNotFound)
}

// AssertUnprocessable checks the status 422.
func (r *Response) AssertUnprocessable() *Response {
	r.t.Helper()

	return r.AssertStatus(http.StatusUnprocessableEntity)
}

// AssertHeader checks a header of the response.
func (r *Response) AssertHeader(name, value string) *Response {
	r.t.Helper()

	if got := r.Recorder.Header().Get(name); got != value {
		r.t.Errorf("header %s = %q, want %q", name, got, value)
	}

	return r
}

// AssertJSONPath checks the value at a dotted path of the JSON body: "data.0.name", "errors.email".
func (r *Response) AssertJSONPath(path string, want any) *Response {
	r.t.Helper()

	if got := r.JSONPath(path); !reflect.DeepEqual(got, normalize(want)) {
		r.t.Errorf("%s = %v, want %v", path, got, want)
	}

	return r
}

// JSONPath returns the value at a dotted path of the JSON body, such as the token of a new session:
// client.Post("/v1/sessions", login).JSONPath("data.token"). It is nil when the path is missing.
func (r *Response) JSONPath(path string) any {
	r.t.Helper()

	var value any

	if err := json.Unmarshal(r.Recorder.Body.Bytes(), &value); err != nil {
		r.t.Errorf("the body is not JSON: %s", r.Recorder.Body.String())

		return nil
	}

	for _, key := range strings.Split(path, ".") {
		value = child(value, key)
	}

	return value
}

func child(value any, key string) any {
	switch node := value.(type) {
	case map[string]any:
		return node[key]
	case []any:
		if index, err := strconv.Atoi(key); err == nil && index >= 0 && index < len(node) {
			return node[index]
		}
	}

	return nil
}

// normalize gives the expected value the types of decoded JSON, so that 1 equals 1.0.
func normalize(value any) any {
	encoded, err := json.Marshal(value)

	if err != nil {
		return value
	}

	var decoded any

	_ = json.Unmarshal(encoded, &decoded)

	return decoded
}
