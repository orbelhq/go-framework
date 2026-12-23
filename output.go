package orbel

import (
	"fmt"
	"net/http"
	"net/url"
	"reflect"

	"github.com/orbelhq/go-framework/v2/internal/validation"
	"github.com/orbelhq/go-framework/v2/store"
)

// None is the input of a route that takes none, and the output of a route that answers 204 No Content:
//
//	func (h Handler) Delete(r *orbel.Request, in Params) (orbel.None, error) {
//		return orbel.None{}, h.users.Delete(r.Context(), in.ID)
//	}
type None struct{}

// Created is the 201 of a handler that created a resource, with its Location: the path of the request, then the id of
// the body.
//
//	return orbel.Created[Response]{Body: NewResponse(user)}, nil // Location: /v1/users/3
type Created[T any] struct {
	// Body is the resource, a struct with an "id" in JSON.
	Body T
}

// Response is what a handler returns to choose the status or the headers of its answer, such as a Set-Cookie. Body goes
// in {"data": ...}; a Response[None] has no body.
type Response[T any] struct {
	// Status is the status of the answer: 200 by default, 204 for a Response[None].
	Status int
	// Header holds the headers of the answer: each replaces the header of the same name that the API set, such as
	// Cache-Control or Content-Type, except Vary, Set-Cookie, Link and Access-Control-Expose-Headers, which list
	// values and get its values too. A header without a value changes nothing.
	// Cache-Control keeps the no-store and private that the API or a middleware set; a response that sets a cookie
	// is no-store.
	Header http.Header
	Body   T
}

// WithCookie adds a Set-Cookie header to the response:
//
//	return orbel.Response[TokenResponse]{Body: token}.WithCookie(app.Sessions().Cookie(session)), nil
//
// Such a response is Cache-Control: no-store, so that no cache keeps the cookie, nor the token that often comes with
// it.
func (r Response[T]) WithCookie(cookie *http.Cookie) Response[T] {
	r.Header = r.Header.Clone()
	if r.Header == nil {
		r.Header = http.Header{}
	}

	r.Header.Add("Set-Cookie", cookie.String())

	return r
}

// reply is the answer of a handler: a status, its headers, and the body of {"data": ...} unless it is empty.
type reply struct {
	status  int
	header  http.Header
	body    any
	isEmpty bool
	// isResource tells whether the body is what a GET of the resource answers.
	isResource bool
}

// path is the path of the resource that a write answers: the one that it created, or the one that it changed. The
// answer of an action or of a DELETE is not a version of its path, and has none.
func (answer reply) path(r *http.Request) string {
	isChange := r.Method == http.MethodPut || r.Method == http.MethodPatch

	switch {
	case answer.status == http.StatusCreated:
		return answer.header.Get("Location")
	case answer.status == http.StatusOK && isChange:
		return r.URL.EscapedPath()
	}

	return ""
}

// output is what the type of a handler says of its answer: its status, the type of its data, nil without a body, and
// whether the data is a page.
type output struct {
	status      int
	body        reflect.Type
	isPaginated bool
	err         error
}

// shows tells whether the output is what the other one shows of a resource: the same struct, which is its name.
func (o output) shows(other output) bool {
	return o.body == other.body && !o.isPaginated && o.body != nil && o.body.Kind() == reflect.Struct
}

// shaped is an output that is more than its data: None, Created or Response.
type shaped interface {
	shape() output
	reply(r *Request) reply
}

// paginated is a store.Page.
type paginated interface {
	Meta() store.Meta
	Contents() any
}

var (
	paginatedType = reflect.TypeFor[paginated]()
	metaType      = reflect.TypeFor[store.Meta]()
)

// outputOf reads the type that a handler returns.
func outputOf(kind reflect.Type) output {
	if shaped, isShaped := reflect.TypeAssert[shaped](reflect.Zero(kind)); isShaped {
		return shaped.shape()
	}

	return dataOf(kind)
}

// dataOf is the 200 of a value of the type, a page of its entries for a store.Page.
func dataOf(kind reflect.Type) output {
	read := output{status: http.StatusOK, body: kind, isPaginated: kind.Implements(paginatedType)}
	if read.isPaginated {
		entries, _ := kind.FieldByName("Entries")
		read.body = entries.Type
	}

	_, read.err = schemaOf(read.body)

	return read
}

// replyOf is the reply of what a handler returned.
func replyOf(r *Request, out any) reply {
	if shaped, isShaped := out.(shaped); isShaped {
		return shaped.reply(r)
	}

	return reply{status: http.StatusOK, body: out}
}

func (None) shape() output { return output{status: http.StatusNoContent} }

func (None) reply(*Request) reply { return reply{status: http.StatusNoContent, isEmpty: true} }

func (c Created[T]) shape() output {
	read := dataOf(reflect.TypeFor[T]())
	read.status = http.StatusCreated

	if idOf(reflect.TypeFor[T]()) == nil {
		read.err = fmt.Errorf(`%s has no field json:"id", which the Location of a Created needs`, reflect.TypeFor[T]())
	}

	return read
}

func (c Created[T]) reply(r *Request) reply {
	id := reflect.ValueOf(c.Body).FieldByIndex(idOf(reflect.TypeFor[T]()))
	location := r.URL.EscapedPath() + "/" + url.PathEscape(fmt.Sprint(id.Interface()))

	return reply{status: http.StatusCreated, header: http.Header{"Location": {location}}, body: c.Body}
}

// idOf is the place of the id of a struct, nil without one.
func idOf(kind reflect.Type) []int {
	if kind.Kind() != reflect.Struct {
		return nil
	}

	for _, field := range validation.Fields(kind) {
		if validation.JSONName(field) == "id" {
			return field.Index
		}
	}

	return nil
}

func (r Response[T]) shape() output {
	return outputOf(reflect.TypeFor[T]())
}

func (r Response[T]) reply(request *Request) reply {
	answer := replyOf(request, r.Body)
	answer.header = r.Header

	if r.Status != 0 {
		answer.status = r.Status
	}

	return answer
}
