package orbel

import (
	"mime/multipart"
	"net/http"
	"strconv"

	"github.com/orbelhq/go-framework/data"
)

// Request is what a handler receives: the HTTP request, with its path parameters in PathValue, its validated
// input and its page.
type Request struct {
	*http.Request

	input   Input
	page    data.Page
	session *Session
	writer  http.ResponseWriter
}

// SetCookie adds a Set-Cookie header to the response: r.SetCookie(app.Sessions.Cookie(session)).
func (r *Request) SetCookie(cookie *http.Cookie) {
	http.SetCookie(r.writer, cookie)
}

// ID is the {id} of the path.
func (r *Request) ID() int {
	return r.Int("id")
}

// Int is an integer parameter of the path, {user_id} for Int("user_id"); 0 when it is missing. Read a text
// parameter with r.PathValue("slug").
func (r *Request) Int(name string) int {
	number, _ := strconv.Atoi(r.PathValue(name))

	return number
}

// Input holds the fields of the body, or of the query string for a GET, that the rules of the route declare.
func (r *Request) Input() Input {
	return r.input
}

// Page is the page asked by ?page=2&per_page=20: 20 items by default, 100 at most.
func (r *Request) Page() data.Page {
	return r.page
}

// Input is the validated input of a request: field => value.
type Input map[string]any

// String returns a text field, or "" when it is missing.
func (in Input) String(field string) string {
	text, _ := in[field].(string)

	return text
}

// Int returns an integer field, or 0 when it is missing.
func (in Input) Int(field string) int {
	number, _ := in[field].(int)

	return number
}

// Bool returns a boolean field, or false when it is missing.
func (in Input) Bool(field string) bool {
	value, _ := in[field].(bool)

	return value
}

// File returns an uploaded file of a multipart/form-data request, validated with file or image, or nil.
func (in Input) File(field string) *multipart.FileHeader {
	file, _ := in[field].(*multipart.FileHeader)

	return file
}
