package orbel

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/orbelhq/go-framework/v2/domain"
	"github.com/orbelhq/go-framework/v2/internal/validation"
	"github.com/orbelhq/go-framework/v2/problem"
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
// with its status. Any other error is a 500: it is logged, and its message only reaches the client in debug.
func (a *App) writeError(w http.ResponseWriter, r *http.Request, err error) {
	known := problemOf(err)
	if known == nil {
		known = problem.New(http.StatusInternalServerError, "").WithCause(err)

		if a.config.Debug {
			known.Detail = err.Error()
		}
	}

	if known.Status >= http.StatusInternalServerError {
		a.logInternal(r, cmp.Or(known.Cause, error(known)))
	}

	mergeHeaders(w.Header(), known.Header)

	if known.Status == http.StatusUnauthorized {
		w.Header().Set("Cache-Control", "no-store")
	}

	a.write(w, r, document{status: known.Status, media: problem.MediaType, value: known.Document()})
}

// problemOf is the problem of an error that the client may know, nil for an internal one.
func problemOf(err error) *problem.Error {
	if known, ok := errors.AsType[*problem.Error](err); ok {
		return known
	}

	if missing, ok := errors.AsType[*domain.NotFoundError](err); ok {
		return problem.New(http.StatusNotFound, missing.Error())
	}

	return refusalOf(err)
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
