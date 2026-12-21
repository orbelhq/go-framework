package orbel

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/orbelhq/go-framework/data"
)

// Request is what a handler receives: the HTTP request, with its path parameters in PathValue, its validated
// input (read with orbel.Input) and its page.
type Request struct {
	*http.Request

	input   any
	page    data.Page
	session *Session
	writer  http.ResponseWriter
}

// SetCookie adds a Set-Cookie header to the response: r.SetCookie(app.Sessions().Cookie(session)). Such a response is
// Cache-Control: no-store, so that no cache keeps the cookie, nor the token that often comes with it.
func (r *Request) SetCookie(cookie *http.Cookie) {
	http.SetCookie(r.writer, cookie)
	r.writer.Header().Set("Cache-Control", "no-store")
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

// Page is the page asked by ?page=2&per_page=20: 20 items by default, 100 at most.
func (r *Request) Page() data.Page {
	return r.page
}

// Input is the validated input of the route, the struct that the route declares with Input:
//
//	params := orbel.Input[users.CreateParams](r)
//
// It panics when the route declares no input of this type.
func Input[T any](r *Request) T {
	input, ok := r.input.(T)

	if !ok {
		panic(fmt.Sprintf("orbel: %s %s declares no input of type %T", r.Method, r.URL.Path, *new(T)))
	}

	return input
}
