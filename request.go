package orbel

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"

	"github.com/orbelhq/go-framework/problem"
	"github.com/orbelhq/go-framework/store"
)

// Request is what a handler receives beside its input: the HTTP request, with its path parameters in PathValue,
// and its page.
type Request struct {
	*http.Request

	route   *Route
	input   any
	page    store.PageRequest
	session *Session
}

// Location is the URL of a resource under the path of the request, with its id: r.Location(user.ID) is
// /v1/users/3 on POST /v1/users, the version included when the request chose it with Accept-Version.
func (r *Request) Location(id any) string {
	return resolveVersion(r.Request) + "/" + url.PathEscape(fmt.Sprint(id))
}

// ID is the {id} of the path. It panics on a route without {id}, where it could only give 0: read another
// parameter with r.Int("user_id").
func (r *Request) ID() int {
	if r.PathValue("id") == "" {
		panic("orbel: r.ID() on a route without {id}")
	}

	return r.Int("id")
}

// Int is an integer parameter of the path, {user_id} for Int("user_id"); 0 when it is missing. Read a text
// parameter with r.PathValue("slug").
func (r *Request) Int(name string) int {
	number, _ := strconv.Atoi(r.PathValue(name))

	return number
}

// Page is the page asked by ?page=2&per_page=20 on a route that answers a store.Page: 20 items by default, 100 at most.
func (r *Request) Page() store.PageRequest {
	return r.page
}

// readPage reads ?page= and ?per_page= of a paginated route, and answers 400 for a page out of range.
func readPage(r *http.Request) (store.PageRequest, error) {
	query := r.URL.Query()
	number := positive(query.Get("page"), 1)
	size := positive(query.Get("per_page"), store.DefaultPageSize)

	if outOfRange(number, size) {
		detail := fmt.Sprintf("Use page >= 1 and per_page between 1 and %d.", store.MaxPageSize)

		return store.PageRequest{}, problem.New(http.StatusBadRequest, detail)
	}

	return store.PageRequest{Number: number, Size: size}, nil
}

// outOfRange tells whether the page cannot be read: a number below 1, per_page beyond the maximum, or a page past
// math.MaxInt / per_page, whose offset would overflow.
func outOfRange(number, size int) bool {
	return min(number, size) < 1 || size > store.MaxPageSize || number > math.MaxInt/size
}

// positive reads a whole number, the fallback for an empty value, and 0 for a value that is not a whole number.
func positive(value string, fallback int) int {
	if value == "" {
		return fallback
	}

	number, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}

	return number
}
