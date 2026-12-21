package orbel

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"

	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/problem"
)

// Request is what a handler receives: the HTTP request, with its path parameters in PathValue, its validated
// input (read with orbel.Input) and its page.
type Request struct {
	*http.Request

	route   *Route
	input   any
	page    data.PageRequest
	session *Session
}

// Location is the URL of a resource under the path of the request, with its id: r.Location(user.ID) is
// /v1/users/3 on POST /v1/users, the version included when the request chose it with Accept-Version.
func (r *Request) Location(id any) string {
	return resolveVersion(r.Request) + "/" + url.PathEscape(fmt.Sprint(id))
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

// Page is the page asked by ?page=2&per_page=20 on a route declared Paginated: 20 items by default, 100 at most.
func (r *Request) Page() data.PageRequest {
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

// readPage reads ?page= and ?per_page= of a paginated route, and answers 400 for a page out of range.
func readPage(r *http.Request) (data.PageRequest, error) {
	query := r.URL.Query()
	number, numberOK := positive(query.Get("page"), 1)
	size, sizeOK := positive(query.Get("per_page"), data.DefaultPageSize)

	// A page past math.MaxInt / per_page would overflow its offset.
	if !numberOK || !sizeOK || size > data.MaxPageSize || number > math.MaxInt/size {
		detail := fmt.Sprintf("Use page >= 1 and per_page between 1 and %d.", data.MaxPageSize)

		return data.PageRequest{}, problem.New(http.StatusBadRequest, detail)
	}

	return data.PageRequest{Number: number, Size: size}, nil
}

// positive reads a whole number of at least 1, or the fallback for an empty value; false when it is not one.
func positive(value string, fallback int) (int, bool) {
	if value == "" {
		return fallback, true
	}

	number, err := strconv.Atoi(value)

	return number, err == nil && number >= 1
}
