package orbel

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"runtime/debug"
	"slices"

	"github.com/orbelhq/go-framework/v2/domain"
	"github.com/orbelhq/go-framework/v2/internal/validation"
	"github.com/orbelhq/go-framework/v2/problem"
	"github.com/orbelhq/go-framework/v2/store"
)

// panicError is a panic of a handler: its value reaches the client in debug, its stack only the log.
type panicError struct {
	value any
	stack []byte
}

func (e *panicError) Error() string {
	return fmt.Sprintf("panic: %v", e.value)
}

// recoverPanic answers a panic of a handler with a 500 problem, logged with its stack like any internal error.
// http.ErrAbortHandler, even wrapped, goes on to net/http, which aborts the connection.
func (a *App) recoverPanic(w http.ResponseWriter, r *http.Request) {
	value := recover()
	if value == nil {
		return
	}

	if err, isError := value.(error); isError && errors.Is(err, http.ErrAbortHandler) {
		panic(value)
	}

	a.writeError(w, r, &panicError{value: value, stack: debug.Stack()})
}

// writeError renders the error as a problem document (RFC 9457): a *problem.Error as it is, a refusal of the domain
// with its status, an error of the project as its rule says. A database that cannot answer is a 503. Any other error is
// a 500: it is logged, and its message only reaches the client in debug. Once the client left, only a panic is an error
// of the server: see abandon.
func (a *App) writeError(w http.ResponseWriter, r *http.Request, err error) {
	known := complete(cmp.Or(problemOf(err), a.ruled(err), overdueOf(r, err), a.outageOf(err), a.internal(err)),
		w.Header())

	if known.Status >= http.StatusInternalServerError {
		if isAbandoned(r, err) {
			a.abandon(w, r, err)

			return
		}

		a.logInternal(r, cmp.Or(known.Cause, error(known)))
	}

	mergeHeaders(w.Header(), known.Header)

	if known.Status == http.StatusUnauthorized {
		w.Header().Set("Cache-Control", "no-store")
	}

	a.write(w, r, document{status: known.Status, media: problem.MediaType, value: problemDocument(r, known)})
}

// statusClientClosedRequest is the status that the access log shows for a request whose client left before its answer,
// as proxies write it: no one receives it.
const statusClientClosedRequest = 499

// isAbandoned tells whether the request failed because its client left, or because the server stops: its context was
// cancelled. A panic is a mistake of the code all the same.
func isAbandoned(r *http.Request, err error) bool {
	_, isPanic := errors.AsType[*panicError](err)

	return !isPanic && errors.Is(r.Context().Err(), context.Canceled)
}

// abandon ends a request that nobody waits for: it is no error of the server, and is logged at the debug level.
func (a *App) abandon(w http.ResponseWriter, r *http.Request, err error) {
	a.config.Logger.LogAttrs(r.Context(), slog.LevelDebug, "request cancelled", slog.Any("error", err),
		slog.String("method", r.Method), slog.String("path", r.URL.Path))
	w.WriteHeader(statusClientClosedRequest)
}

// problemDocument is the problem as this request gets it: its instance is the id of the request, that the log has too,
// unless the problem names its own in an extension.
func problemDocument(r *http.Request, known *problem.Error) map[string]any {
	content := known.Document()
	if content["instance"] == nil {
		content["instance"] = instanceOf(requestID(r))
	}

	return content
}

// instanceOf is the URI of the problem that a request got (RFC 9457 §3.1.5).
func instanceOf(id string) string {
	return "urn:orbel:request:" + id
}

// internal is the 500 of an error that no client may know, whose message is shown in debug.
func (a *App) internal(err error) *problem.Error {
	unknown := problem.New(http.StatusInternalServerError, "").WithCause(err)

	if a.config.Debug {
		unknown.Detail = err.Error()
	}

	return unknown
}

// complete is the problem with the header that its status needs: a 401 has a challenge (RFC 9110 §15.5.2), and a 405
// without Allow (§15.5.6) is a 500, as the code forgot it. sent are the headers that the response already has.
func complete(known *problem.Error, sent http.Header) *problem.Error {
	header := canonicalHeader(known.Header)

	switch {
	case known.Status == http.StatusUnauthorized && header.Get("WWW-Authenticate") == "":
		whole := *known
		whole.Header = known.Header.Clone()

		return whole.WithHeader("WWW-Authenticate", "Bearer")
	case known.Status == http.StatusMethodNotAllowed && header.Get("Allow")+sent.Get("Allow") == "":
		return problem.New(http.StatusInternalServerError, "").WithCause(errors.New("orbel: a 405 names its Allow"))
	}

	return known
}

// ProblemRule gives a problem to the errors of a type, or to one error: see ProblemOf and ProblemIs.
type ProblemRule struct {
	status  int
	uri     string
	title   string
	name    string
	message func(err error) (string, bool)
	// answers is the error or the type of errors that the rule answers.
	answers any
	// mistake is why no API can have the rule, empty for a right one.
	mistake string
}

// ProblemOf answers the errors of type E with a status from 400 to 499: orbel.ProblemOf[*domain.MissingError](404).
func ProblemOf[E error](status int) ProblemRule {
	return ProblemRule{
		status: status, name: reflect.TypeFor[E]().String(), mistake: widthOf(reflect.TypeFor[E]()),
		answers: reflect.TypeFor[E](),
		message: func(err error) (string, bool) {
			known, ok := errors.AsType[E](err)
			if !ok {
				return "", false
			}

			return known.Error(), true
		},
	}
}

// widthOf is the mistake of a rule for error, or for another interface that every error made by fmt.Errorf has.
func widthOf(kind reflect.Type) string {
	if !reflect.TypeOf(fmt.Errorf("%w", http.ErrAbortHandler)).AssignableTo(kind) {
		return ""
	}

	return fmt.Sprintf("ProblemOf[%s] would show every internal error to the client: name a type of your domain", kind)
}

// ProblemIs answers one error, as errors.Is knows it, with a status from 400 to 499:
//
//	orbel.ProblemIs(domain.ErrClosed, 409) // var ErrClosed = errors.New("the order is closed")
//
// The client reads the message of the target, never that of an error which wraps it with %w.
func ProblemIs(target error, status int) ProblemRule {
	if target == nil {
		return ProblemRule{mistake: "ProblemIs needs an error, not nil"}
	}

	return ProblemRule{
		status: status, name: fmt.Sprintf("the error %q", target), answers: target,
		message: func(err error) (string, bool) {
			if !errors.Is(err, target) {
				return "", false
			}

			return target.Error(), true
		},
	}
}

// check refuses a rule that would answer an error of the server, or show one.
func (rule ProblemRule) check() error {
	if rule.mistake != "" {
		return errors.New(rule.mistake)
	}

	if rule.status < 400 || rule.status > 499 {
		return fmt.Errorf("%s is answered with a status from 400 to 499, not %d", rule.name, rule.status)
	}

	return nil
}

// checkTwin refuses a rule that would never answer: the first one of its error does.
func (rule ProblemRule) checkTwin(others []ProblemRule) error {
	isTwin := func(other ProblemRule) bool { return rule.answers == other.answers }

	// An error whose value cannot be compared has no twin that errors.Is would know.
	if !reflect.ValueOf(rule.answers).Comparable() || !slices.ContainsFunc(others, isTwin) {
		return nil
	}

	return fmt.Errorf("%s has two problems: give it one", rule.name)
}

// WithType names the problem (RFC 9457 §3.1) by a URI and a title, each empty for its default:
//
//	orbel.ProblemOf[*domain.ClosedError](409).WithType("https://example.com/problems/closed", "The order is closed")
func (rule ProblemRule) WithType(uri, title string) ProblemRule {
	rule.uri, rule.title = uri, title

	return rule
}

// ruled is the problem that the project gave to the error, nil without one.
func (a *App) ruled(err error) *problem.Error {
	for _, rule := range a.problems {
		if detail, ok := rule.message(err); ok {
			return problem.New(rule.status, detail).WithType(rule.uri, rule.title).WithCause(err)
		}
	}

	return nil
}

// problemOf is the problem of an error that the client may know, nil for an internal one.
func problemOf(err error) *problem.Error {
	if known, ok := errors.AsType[*problem.Error](err); ok {
		return known
	}

	if missing, ok := errors.AsType[*domain.NotFoundError](err); ok {
		return problem.New(http.StatusNotFound, missing.Error())
	}

	if unsorted, ok := errors.AsType[*store.UnknownSortError](err); ok {
		return invalidInput(validation.Errors{"sort": {unsorted.Error()}})
	}

	return refusalOf(err)
}

// outageOf is the 503 of a statement that the database could not answer, which is no fault of the code; nil for another
// error.
func (a *App) outageOf(err error) *problem.Error {
	switch {
	case a.db.IsBusy(err):
		return problem.New(http.StatusServiceUnavailable, "The API is busy. Try again in a moment.").
			WithHeader("Retry-After", "1").WithCause(err)
	case a.db.Dialect.IsLost(err):
		// Without Retry-After: a client that sends its POST again could make the change twice.
		return problem.New(http.StatusServiceUnavailable,
			"The API lost its connection to the data. Read what is stored before you send a change again.").WithCause(err)
	default:
		return nil
	}
}

// refusalOf is the 409 of a business rule, or the 422 of a value that must be unique; nil for another error.
func refusalOf(err error) *problem.Error {
	if refused, ok := errors.AsType[*domain.RefusedError](err); ok {
		return problem.New(http.StatusConflict, refused.Message)
	}

	if taken, ok := errors.AsType[*domain.TakenError](err); ok {
		return invalidInput(validation.Errors{taken.Field: {taken.Error()}})
	}

	return nil
}

// logInternal logs the error behind a 500 or more, which the client never reads outside debug, with the stack of a
// panic.
func (a *App) logInternal(r *http.Request, err error) {
	attrs := []slog.Attr{
		slog.Any("error", err), slog.String("method", r.Method), slog.String("path", r.URL.Path),
	}

	if panicked, ok := errors.AsType[*panicError](err); ok {
		attrs = append(attrs, slog.String("stack", string(panicked.stack)))
	}

	a.config.Logger.LogAttrs(r.Context(), slog.LevelError, "internal error", attrs...)
}
