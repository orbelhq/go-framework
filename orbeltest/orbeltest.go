// Package orbeltest sends requests to an Orbel API without a server, for its tests:
//
//	api := orbeltest.New(t, bootstrap.API)
//	res := api.Post("/v1/users", users.CreateParams{Email: "ada@example.com", Name: "Ada"})
//
//	if res.Status != http.StatusCreated {
//		t.Fatalf("POST /v1/users = %d, want 201; body: %s", res.Status, res.Body)
//	}
package orbeltest

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/database"
	"github.com/orbelhq/go-framework/v3/internal/domains"
)

// Client sends requests to the API of one test.
type Client struct {
	tb  testing.TB
	app *orbel.App
}

// New builds the API of the declaration for the test, with the configuration of Config after the changes. It fails the
// test when bootstrap/domains_gen.go does not hold the domains of internal/:
//
//	api := orbeltest.New(t, bootstrap.API, func(cfg *orbel.Config) { cfg.SessionCookie = true })
func New(tb testing.TB, declare func(app *orbel.App), changes ...func(cfg *orbel.Config)) *Client {
	tb.Helper()

	checkDomains(tb)

	cfg := Config(tb)
	for _, change := range changes {
		change(&cfg)
	}

	app, err := orbel.New(cfg, declare)
	if err != nil {
		tb.Fatalf("cannot build the API: %v", err)
	}

	tb.Cleanup(func() { _ = app.Close() })

	return &Client{tb: tb, app: app}
}

// checkDomains fails the test of a project that would serve other domains than the folders of internal/.
func checkDomains(tb testing.TB) {
	tb.Helper()

	isStale, err := domains.IsStale(os.DirFS(projectFolder()))
	if err != nil {
		tb.Fatalf("cannot serve the domains of the project: %v", err)
	}

	if isStale {
		tb.Fatalf("%s is not up to date with the folders of internal/: run go generate ./...", domains.File)
	}
}

// App is the API the client sends its requests to, to reach its storage, its cache or its sessions in a test.
func (c *Client) App() *orbel.App {
	return c.app
}

// Config is the configuration of a test, made from nothing: of the environment and of .env, a test only reads
// DATABASE_URL, for the kind of its database. With SQLite, the database is in a temporary folder, as the cache and the
// uploads are. On PostgreSQL or MySQL, it is app_test beside the app of DATABASE_URL: the project creates it once, each
// test finds it empty but for what the migrations write, and none may call t.Parallel.
func Config(tb testing.TB) orbel.Config {
	tb.Helper()

	folder := tb.TempDir()
	cfg := orbel.Config{
		Environment: "testing", DatabaseURL: newDatabase(tb, folder),
		CachePath: filepath.Join(folder, "cache"), UploadPath: filepath.Join(folder, "uploads"),
	}

	migrations := filepath.Join(projectFolder(), "database", "migrations")
	if _, err := os.Stat(migrations); err != nil {
		return cfg
	}

	if _, err := database.MigrateURL(tb.Context(), cfg.DatabaseURL, migrations); err != nil {
		tb.Fatalf("cannot migrate the database of the test: %v", err)
	}

	return cfg
}

// projectFolder is the folder of go.mod, above the one of the test: go test runs in the folder of the package.
func projectFolder() string {
	folder, _ := os.Getwd()

	for above := filepath.Dir(folder); above != folder; above = filepath.Dir(folder) {
		if _, err := os.Stat(filepath.Join(folder, "go.mod")); err == nil {
			return folder
		}

		folder = above
	}

	return folder
}

// Get sends a GET request to localhost, or to the host of a Host header; headers come in pairs:
// api.Get("/users", "Accept-Version", "1").
func (c *Client) Get(path string, headers ...string) *Response {
	return c.Send(c.request(http.MethodGet, path, nil), headers...)
}

// Post sends body as JSON.
func (c *Client) Post(path string, body any, headers ...string) *Response {
	return c.Send(c.request(http.MethodPost, path, body), headers...)
}

// Put sends body as JSON.
func (c *Client) Put(path string, body any, headers ...string) *Response {
	return c.Send(c.request(http.MethodPut, path, body), headers...)
}

// Patch sends body as JSON.
func (c *Client) Patch(path string, body any, headers ...string) *Response {
	return c.Send(c.request(http.MethodPatch, path, body), headers...)
}

// PostForm sends a multipart/form-data body: text fields and files.
//
//	api.PostForm("/v1/avatars", orbeltest.Form{"name": "Ada", "avatar": orbeltest.File("ada.png", png)})
func (c *Client) PostForm(path string, form Form, headers ...string) *Response {
	c.tb.Helper()

	body, contentType := formBody(form)
	request := httptest.NewRequestWithContext(c.tb.Context(), http.MethodPost, path, body)
	request.Header.Set("Content-Type", contentType)

	return c.Send(request, headers...)
}

// formBody encodes the form as multipart/form-data and returns it with its content type.
func formBody(form Form) (*bytes.Buffer, string) {
	var body bytes.Buffer

	writer := multipart.NewWriter(&body)

	for _, field := range slices.Sorted(maps.Keys(form)) {
		writeField(writer, field, form[field])
	}

	_ = writer.Close()

	return &body, writer.FormDataContentType()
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

// writeField adds a text field or a file to the form. A multipart writer on a bytes.Buffer cannot fail: the buffer
// grows as needed.
func writeField(writer *multipart.Writer, field string, value any) {
	file, ok := value.(FormFile)

	if !ok {
		_ = writer.WriteField(field, fmt.Sprint(value))

		return
	}

	part, _ := writer.CreateFormFile(field, file.Name)
	_, _ = part.Write(file.Content)
}

// Delete sends a DELETE request.
func (c *Client) Delete(path string, headers ...string) *Response {
	return c.Send(c.request(http.MethodDelete, path, nil), headers...)
}

// request is a request with a body as JSON, none when it is nil.
func (c *Client) request(method, path string, body any) *http.Request {
	c.tb.Helper()

	request := httptest.NewRequestWithContext(c.tb.Context(), method, path, c.encode(body))
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	return request
}

// encode returns body as JSON, or no body when it is nil; a body that JSON cannot encode fails the test.
func (c *Client) encode(body any) io.Reader {
	c.tb.Helper()

	if body == nil {
		return http.NoBody
	}

	encoded, err := json.Marshal(body)
	if err != nil {
		c.tb.Fatalf("cannot encode the body: %v", err)
	}

	return bytes.NewReader(encoded)
}

// Send sends any other request, such as httptest.NewRequest(http.MethodOptions, "/v1/users", nil), with the headers.
func (c *Client) Send(request *http.Request, headers ...string) *Response {
	c.tb.Helper()
	c.setHeaders(request, headers)

	recorder := httptest.NewRecorder()
	c.app.ServeHTTP(recorder, request)

	return &Response{Status: recorder.Code, Header: recorder.Header(), Body: recorder.Body.Bytes(), tb: c.tb}
}

// setHeaders gives the request the headers, in pairs: an odd number fails the test. Its host is the one of a Host
// header, localhost without one.
func (c *Client) setHeaders(request *http.Request, headers []string) {
	c.tb.Helper()

	if len(headers)%2 != 0 {
		c.tb.Fatalf("%s %s: the headers come in pairs, name then value: %q", request.Method, request.URL, headers)
	}

	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}

	// As net/http does, the host is a field of the request and not a header.
	request.Host = cmp.Or(request.Header.Get("Host"), "localhost")
	request.Header.Del("Host")
}

// Response is the answer of the API: compare its fields with what the test wants, and read its JSON with Decode.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
	tb     testing.TB
}

// Decode reads the JSON body into v, as json.Unmarshal does, and fails the test when it cannot:
//
//	var created struct {
//		Body users.Response `json:"data"`
//	}
//	res.Decode(&created)
func (r *Response) Decode(v any) {
	r.tb.Helper()

	if err := json.Unmarshal(r.Body, v); err != nil {
		r.tb.Fatalf("cannot decode the body into %T: %v; body: %s", v, err, r.Body)
	}
}
