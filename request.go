package orbel

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"sync/atomic"

	"github.com/orbelhq/go-framework/v2/problem"
	"github.com/orbelhq/go-framework/v2/store"
)

// Request is what a handler receives beside its input: the HTTP request, its page and its session.
type Request struct {
	*http.Request

	route *Route
	// compared tells whether the handler compared If-Match.
	compared atomic.Bool
	page     store.PageRequest
	session  *Session
}

// Page is the page asked by ?page=2&per_page=20 on a route that answers a store.Page: 20 entries by default, 100 at
// most.
func (r *Request) Page() store.PageRequest {
	return r.page
}

// Session is the session of the request, on a route that requires one; nil otherwise.
func (r *Request) Session() *Session {
	return r.session
}

// isSafeMethod tells whether the method changes nothing (RFC 9110 §9.2.1): GET, HEAD or OPTIONS.
func isSafeMethod(method string) bool {
	return isReadMethod(method) || method == http.MethodOptions
}

// isReadMethod tells whether the method reads a resource: GET or HEAD.
func isReadMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead
}

// readPage reads ?page= and ?per_page=, and answers 400 for a page out of range.
func readPage(r *http.Request) (store.PageRequest, error) {
	query := r.URL.Query()
	page := store.PageRequest{
		Number: positive(query.Get("page"), 1), Size: positive(query.Get("per_page"), store.DefaultPageSize),
	}

	if outOfRange(page) {
		detail := fmt.Sprintf("Use page >= 1 and per_page between 1 and %d.", store.MaxPageSize)

		return store.PageRequest{}, problem.New(http.StatusBadRequest, detail)
	}

	return page, nil
}

// outOfRange tells whether the page cannot be read: a number below 1, a size beyond the maximum, or a page whose offset
// would overflow.
func outOfRange(page store.PageRequest) bool {
	return min(page.Number, page.Size) < 1 || page.Size > store.MaxPageSize || page.Number > math.MaxInt/page.Size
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

// precondition is what a route does of If-Match.
type precondition int

const (
	// unchecked refuses it with 412: a client that sends it would believe that it was checked.
	unchecked precondition = iota
	// checked gives it to the handler.
	checked
	// required is checked, and answers 428 to a request without it (RFC 6585 §3).
	required
)

// refuseIfMatch answers a write that sends If-Match, or not, against what its route does of it.
func (route *Route) refuseIfMatch(r *http.Request) error {
	switch {
	case isReadMethod(r.Method):
		return nil
	case r.Header.Get("If-Match") == "":
		return route.precondition.refuseWithout()
	}

	return route.precondition.refuseWith()
}

// refuseWithout is the 428 of a route that needs If-Match.
func (p precondition) refuseWithout() error {
	if p != required {
		return nil
	}

	return problem.New(http.StatusPreconditionRequired,
		"Send If-Match with the ETag that a GET of the resource gives.")
}

// refuseWith is the 412 of a route that does not check If-Match.
func (p precondition) refuseWith() error {
	if p != unchecked {
		return nil
	}

	return problem.New(http.StatusPreconditionFailed,
		"This route does not check If-Match: send the request without it.")
}
