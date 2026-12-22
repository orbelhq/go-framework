package orbel

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/orbelhq/go-framework/failure"
	"github.com/orbelhq/go-framework/problem"
	"github.com/orbelhq/go-framework/store"
)

// JSON is a JSON object of any shape, such as the data of a session: orbel.JSON{"user_id": 7}.
type JSON = map[string]any

type paginated interface {
	Meta() store.Meta
	Contents() any
}

// Response is what a handler returns to choose the status or headers of its answer, such as a 201 with its
// Location or a Set-Cookie. Body goes in {"data": ...}; without Body the answer has no body, 204 by default.
type Response struct {
	// Status is the status of the answer: 200 by default, 204 without Body.
	Status int
	// Header holds the headers of the answer: each replaces the header of the same name that the API set, such as
	// Cache-Control or Content-Type, except Vary, Set-Cookie, Link and Access-Control-Expose-Headers, which list
	// values and get its values too. A header without a value changes nothing.
	// Cache-Control keeps the no-store and private that the API or a middleware set; a response that sets a cookie
	// is no-store.
	Header http.Header
	// Body is the value of {"data": ...}, a store.Page for a page.
	Body any
}

// Created is the 201 of a POST that created a resource, with its Location and its data:
//
//	return orbel.Created(r.Location(user.ID), NewResponse(user)), nil
func Created(location string, body any) *Response {
	return &Response{Status: http.StatusCreated, Header: http.Header{"Location": {location}}, Body: body}
}

// WithCookie adds a Set-Cookie header to the response: orbel.Created(...).WithCookie(app.Sessions().Cookie(session)).
// Such a response is Cache-Control: no-store, so that no cache keeps the cookie, nor the token that often comes
// with it.
func (r *Response) WithCookie(cookie *http.Cookie) *Response {
	if r.Header == nil {
		r.Header = http.Header{}
	}

	r.Header.Add("Set-Cookie", cookie.String())

	return r
}

// responseOf is the Response of what a handler returned: itself, or a plain value as its Body.
func responseOf(result any) *Response {
	switch typed := result.(type) {
	case *Response:
		return typed
	case Response:
		return &typed
	}

	return &Response{Body: result}
}

// writeBodiless adds the headers of a response without a body and writes its status, 204 by default.
func (r *Response) writeBodiless(w http.ResponseWriter) {
	mergeHeaders(w.Header(), r.Header)
	w.WriteHeader(cmp.Or(r.Status, http.StatusNoContent))
}

// envelope is the body of a successful response: {"data": ...}, with "meta" for a page.
func envelope(value any) map[string]any {
	if page, ok := value.(paginated); ok {
		return map[string]any{"data": page.Contents(), "meta": page.Meta()}
	}

	return map[string]any{"data": value}
}

// unencodable is the body of a 500 for a value that encoding/json cannot encode.
const unencodable = `{"type":"about:blank","title":"Internal Server Error","status":500}`

// writeJSON writes the value as application/json.
func (a *App) writeJSON(w http.ResponseWriter, r *http.Request, status int, value any) {
	a.writeEncoded(w, r, status, "application/json", value)
}

// writeProblem writes the problem as application/problem+json (RFC 9457).
func (a *App) writeProblem(w http.ResponseWriter, r *http.Request, failure *problem.Error) {
	a.writeEncoded(w, r, failure.Status, "application/problem+json", failure.Document())
}

// writeEncoded writes the value encoded as JSON under the content type. A value that encoding/json cannot encode,
// such as a problem with a channel in its extensions, is logged and answers a bare 500 problem.
func (a *App) writeEncoded(w http.ResponseWriter, r *http.Request, status int, contentType string, value any) {
	content, err := json.Marshal(value)
	if err != nil {
		a.config.Logger.ErrorContext(r.Context(), "unencodable response", slog.Any("error", err))
		status, contentType, content = http.StatusInternalServerError, "application/problem+json", []byte(unencodable)
	}

	w.Header().Set("Content-Type", contentType)
	writeBody(w, r, status, content)
}

// writeError renders the error as a problem document (RFC 9457). Any error that toProblem does not know is a 500: it
// is logged, and its message only reaches the client in debug.
func (a *App) writeError(w http.ResponseWriter, r *http.Request, err error) {
	known := a.problemOf(r, err)
	mergeHeaders(w.Header(), known.Header)

	if known.Status == http.StatusUnauthorized {
		w.Header().Set("Cache-Control", "no-store")
	}

	a.writeProblem(w, r, known)
}

// problemOf is the problem of the error, logged when it is a 500 or more.
func (a *App) problemOf(r *http.Request, err error) *problem.Error {
	known, ok := toProblem(err)
	if !ok {
		return a.internalProblem(r, err, known)
	}

	a.logCause(r, known)

	return known
}

// logCause logs a 500 or more that a handler gave: its cause, which the client never reads, or itself without one.
func (a *App) logCause(r *http.Request, known *problem.Error) {
	if known.Status >= http.StatusInternalServerError {
		a.logInternal(r, cmp.Or(known.Cause, error(known)))
	}
}

// internalProblem logs an internal error, and gives its message to the problem in debug only.
func (a *App) internalProblem(r *http.Request, err error, internal *problem.Error) *problem.Error {
	a.logInternal(r, err)

	if a.config.Debug {
		internal.Detail = err.Error()
	}

	return internal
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

// toProblem is the problem of an error the client may know: a *problem.Error, the failure of a business rule (409,
// 404), a missing model (404) or a write that the storage refuses (409, 507). Any other error is an internal one: a
// bare 500, and false.
func toProblem(err error) (*problem.Error, bool) {
	if known, ok := errors.AsType[*problem.Error](err); ok {
		return known, true
	}

	return failureProblem(err)
}

// failureProblem is the problem of the failure of a business rule, its message as the detail: 409 for a refusal,
// 404 for what does not exist. A refusal wins over a NotFound of the same chain.
func failureProblem(err error) (*problem.Error, bool) {
	if refused, ok := errors.AsType[failure.Refused](err); ok {
		return problem.New(http.StatusConflict, string(refused)), true
	}

	if notFound, ok := errors.AsType[failure.NotFound](err); ok {
		return problem.New(http.StatusNotFound, string(notFound)), true
	}

	return storeProblem(err)
}

// storeProblem is the 404 of a missing model, or the problem of a write that the storage refuses.
func storeProblem(err error) (*problem.Error, bool) {
	if notFound, ok := errors.AsType[*store.NotFoundError](err); ok {
		return problem.New(http.StatusNotFound, notFound.Error()+"."), true
	}

	return refusedWrite(err)
}

// refusedWrite is the 409 of a conflict with a stored row, the 507 of a full JSON table, whose cause the API logs, or a
// bare 500 and false.
func refusedWrite(err error) (*problem.Error, bool) {
	if errors.Is(err, store.ErrConflict) {
		return problem.New(http.StatusConflict,
			"The data conflicts with a stored row, such as a value that must be unique."), true
	}

	if errors.Is(err, store.ErrFull) {
		return problem.New(http.StatusInsufficientStorage, "The storage is full.").WithCause(err), true
	}

	return problem.New(http.StatusInternalServerError, ""), false
}

// writeResult writes what the handler returned: a *Response as it says, nil as 204, any other value as 200. A
// response that sets a cookie is never stored by a cache. A 200 to a GET answers with the ETag of its body, and
// 304 without the body when If-None-Match already names it. A value that encoding/json cannot encode is an error,
// written before anything of the response.
func writeResult(w http.ResponseWriter, r *http.Request, result any) error {
	response := responseOf(result)

	if response.Body == nil {
		response.writeBodiless(w)

		return nil
	}

	return response.send(w, r)
}

// send encodes the body in its envelope and writes it; a body that encoding/json cannot encode is an error.
func (r *Response) send(w http.ResponseWriter, request *http.Request) error {
	content, err := json.Marshal(envelope(r.Body))
	if err != nil {
		return fmt.Errorf("orbel: the response cannot be JSON: %w", err)
	}

	w.Header().Set("Content-Type", "application/json")
	r.sendJSON(w, request, content)

	return nil
}

// sendJSON writes the JSON body with the status of the response, compressed when the client takes gzip.
func (r *Response) sendJSON(w http.ResponseWriter, request *http.Request, content []byte) {
	mergeHeaders(w.Header(), r.Header)
	status := cmp.Or(r.Status, http.StatusOK)
	gzipped := negotiateGzip(w.Header(), request, len(content))

	if status == http.StatusOK && notModified(w, request, entityTag(content), gzipped) {
		return
	}

	content = compressIf(gzipped, w.Header(), content)
	w.WriteHeader(status)
	writeContent(w, request, content)
}

// compressIf is the content compressed with gzip when the response is gzipped, as it is otherwise.
func compressIf(gzipped bool, header http.Header, content []byte) []byte {
	if !gzipped {
		return content
	}

	return compress(header, content)
}

// writeContent writes the body, but to a HEAD request, which gets the headers of a GET without its body.
func writeContent(w http.ResponseWriter, r *http.Request, content []byte) {
	if r.Method != http.MethodHead {
		_, _ = w.Write(content)
	}
}
