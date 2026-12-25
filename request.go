package orbel

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/orbelhq/go-framework/v3/internal/validation"
	"github.com/orbelhq/go-framework/v3/problem"
	"github.com/orbelhq/go-framework/v3/store"
)

// Request is what a handler receives beside its input: the HTTP request, its page and its session.
type Request struct {
	*http.Request

	route *mountedRoute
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
	query := queryOf(r)
	page := store.PageRequest{
		Number: positive(query["page"], 1), Size: positive(query["per_page"], store.DefaultPageSize),
	}

	if outOfRange(page) {
		detail := fmt.Sprintf("Use page between 1 and %d and per_page between 1 and %d.", maxPage, store.MaxPageSize)

		return store.PageRequest{}, problem.New(http.StatusBadRequest, detail)
	}

	return page, nil
}

// maxPage is the last page that a client may ask for: its offset fits in the integers of every database.
const maxPage = 1_000_000_000

// outOfRange tells whether the page cannot be read: a number or a size below 1 or beyond its maximum.
func outOfRange(page store.PageRequest) bool {
	return min(page.Number, page.Size) < 1 || page.Size > store.MaxPageSize || page.Number > maxPage
}

// positive reads the last text as an integer from 1, the fallback without a text, and 0 for any other text.
func positive(texts []string, fallback int) int {
	texts = validation.WithoutEmpty(texts)
	if len(texts) == 0 {
		return fallback
	}

	text := texts[len(texts)-1]
	number, _ := strconv.Atoi(text)

	if !isInteger(text) {
		return 0
	}

	return number
}

// queryOf are the texts of each name of the query string. What is badly encoded stays as it was sent, for the field to
// accept or refuse: url.ParseQuery would leave it out, as if the client had not sent it.
func queryOf(r *http.Request) url.Values {
	values := url.Values{}

	for pair := range strings.SplitSeq(r.URL.RawQuery, "&") {
		name, text, _ := strings.Cut(pair, "=")
		values.Add(unescaped(name), unescaped(text))
	}

	return values
}

func unescaped(text string) string {
	if decoded, err := url.QueryUnescape(text); err == nil {
		return decoded
	}

	return text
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
func (route *mountedRoute) refuseIfMatch(r *http.Request) error {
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

// errOverdue is why the context of a request that ran past its deadline ended.
var errOverdue = errors.New("orbel: the request ran past its deadline")

// deadline is how long a route may run: 2 seconds less than Write, after which net/http sends no answer, or half of
// Write when that is shorter, so that the 503 still reaches the client.
func (t Timeouts) deadline() time.Duration {
	return t.Write - min(2*time.Second, t.Write/2)
}

// bounded ends the context of the request at its deadline, and with it a query that a frozen database never answers:
// net/http leaves the context of a request alone when Write ends.
func (a *App) bounded(next http.Handler) http.Handler {
	limit := a.config.Timeouts.deadline()

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, stop := context.WithTimeoutCause(r.Context(), limit, errOverdue)
		defer stop()

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// handlerOf is the routes inside the middlewares, all under the deadline of a request, but for a route of App.Handle
// that does not ask for it: it may stream, or read a profile for longer.
func (s *server) handlerOf(r *http.Request) http.Handler {
	if s.hasRaw && s.reachesUnbounded(r) {
		return s.handler
	}

	return s.bounded
}

// reachesUnbounded tells whether the path and the method are those of a route of App.Handle without RawRoute.Deadline.
func (s *server) reachesUnbounded(r *http.Request) bool {
	parts, isPath := splitPath(r.URL.EscapedPath())

	end := s.tree.find(parts)
	if !isPath || end == nil {
		return false
	}

	route := end.route(r.Method)

	return route != nil && route.raw != nil && !route.isBounded
}

// overdueOf is the 503 of a request that failed past its deadline, nil for another one and for a panic. It has no
// Retry-After: the change may be made, and a client that sends its POST again could make it twice.
func overdueOf(r *http.Request, err error) *problem.Error {
	if _, isPanic := errors.AsType[*panicError](err); isPanic || !errors.Is(context.Cause(r.Context()), errOverdue) {
		return nil
	}

	return problem.New(http.StatusServiceUnavailable,
		"The API did not answer in time. Read what is stored before you send a change again.").WithCause(err)
}
