package orbel

import (
	"net/http"
	"strconv"

	"github.com/orbelhq/go-framework/data"
)

// Request is what an action receives: the HTTP request, its path parameters, its validated input and its page.
type Request struct {
	*http.Request

	params map[string]string
	input  Input
	page   data.Page
}

// ID is the {id} of the path.
func (r *Request) ID() int {
	return r.Int("id")
}

// Int is an integer parameter of the path, {user_id} for Int("user_id"); 0 when it is missing.
func (r *Request) Int(name string) int {
	number, _ := strconv.Atoi(r.params[name])

	return number
}

// Param is a parameter of the path as text, {slug} for Param("slug").
func (r *Request) Param(name string) string {
	return r.params[name]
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
