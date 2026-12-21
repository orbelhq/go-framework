package orbel

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/problem"
)

// JSON is a JSON object of any shape, such as the data of a session: orbel.JSON{"user_id": 7}.
type JSON = map[string]any

type paginated interface {
	Meta() data.Meta
	Data() any
}

// Response is what a handler returns to choose the status or headers of its answer, such as a 201 with its
// Location or a Set-Cookie. Data goes in {"data": ...}; without Data the answer has no body, 204 by default.
type Response struct {
	// Status is the status of the answer: 200 by default, 204 without Data.
	Status int
	// Header holds the headers of the answer, added to those of the API.
	Header http.Header
	// Data is the value of {"data": ...}, a data.Page for a page.
	Data any
}

// Created is the 201 of a POST that created a resource, with its Location and its data:
//
//	return orbel.Created(r.Location(user.ID), NewResponse(user)), nil
func Created(location string, data any) *Response {
	return &Response{Status: http.StatusCreated, Header: http.Header{"Location": {location}}, Data: data}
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

// responseOf is the Response of what a handler returned: itself, or a plain value as its Data.
func responseOf(result any) *Response {
	switch typed := result.(type) {
	case *Response:
		if typed == nil {
			return &Response{}
		}

		return typed
	case Response:
		return &typed
	}

	return &Response{Data: result}
}

// writeHeader adds the headers of the response and writes the status.
func (r *Response) writeHeader(w http.ResponseWriter, status int) {
	for name, values := range r.Header {
		for _, value := range values {
			w.Header().Add(name, value)
		}
	}

	if len(r.Header.Values("Set-Cookie")) > 0 {
		w.Header().Set("Cache-Control", "no-store")
	}

	w.WriteHeader(cmp.Or(r.Status, status))
}

// envelope is the body of a successful response: {"data": ...}, with "meta" for a page.
func envelope(data any) map[string]any {
	if page, ok := data.(paginated); ok {
		return map[string]any{"data": page.Data(), "meta": page.Meta()}
	}

	return map[string]any{"data": data}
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
		a.config.Logger.ErrorContext(r.Context(), "unencodable response", slog.Any("error", err),
			slog.String("request_id", requestID(r)))
		status, contentType, content = http.StatusInternalServerError, "application/problem+json", []byte(unencodable)
	}

	w.Header().Set("Content-Type", contentType)
	writeBody(w, r, status, content)
}

// writeError renders the error as a problem document (RFC 9457). Any error that is not a *problem.Error is a
// 500: it is logged, and its message only reaches the client in debug.
func (a *App) writeError(w http.ResponseWriter, r *http.Request, err error) {
	known, ok := toProblem(err)

	if !ok {
		a.logInternal(r, err)

		if a.config.Debug {
			known.Detail = err.Error()
		}
	} else if known.Status >= http.StatusInternalServerError && known.Cause != nil {
		a.logInternal(r, known.Cause)
	}

	for name, values := range known.Header {
		w.Header()[http.CanonicalHeaderKey(name)] = values
	}

	if known.Status == http.StatusUnauthorized {
		w.Header().Set("Cache-Control", "no-store")
	}

	a.writeProblem(w, r, known)
}

// logInternal logs the error behind a 500 or more, which the client never reads outside debug, with the stack of a
// panic.
func (a *App) logInternal(r *http.Request, err error) {
	attrs := []slog.Attr{
		slog.Any("error", err), slog.String("method", r.Method), slog.String("path", r.URL.Path),
		slog.String("request_id", requestID(r)),
	}

	if panicked, ok := errors.AsType[*panicError](err); ok {
		attrs = append(attrs, slog.String("stack", string(panicked.stack)))
	}

	a.config.Logger.LogAttrs(r.Context(), slog.LevelError, "internal error", attrs...)
}

// toProblem is the problem of an error the client may know: a *problem.Error, a missing model (404) or a conflict
// with a stored row (409). Any other error is an internal one: a bare 500, and false.
func toProblem(err error) (*problem.Error, bool) {
	if known, ok := errors.AsType[*problem.Error](err); ok {
		return known, true
	}

	if notFound, ok := errors.AsType[*data.NotFoundError](err); ok {
		return problem.New(http.StatusNotFound, notFound.Error()+"."), true
	}

	if errors.Is(err, data.ErrConflict) {
		return problem.New(http.StatusConflict,
			"The data conflicts with a stored row, such as a value that must be unique."), true
	}

	return problem.New(http.StatusInternalServerError, ""), false
}

// writeResult writes what the handler returned: a *Response as it says, nil as 204, any other value as 200. A
// response that sets a cookie is never stored by a cache. A 200 to a GET answers with the ETag of its body, and
// 304 without the body when If-None-Match already names it. A value that encoding/json cannot encode is an error,
// written before anything of the response.
func writeResult(w http.ResponseWriter, r *http.Request, result any) error {
	response := responseOf(result)

	if response.Data == nil {
		response.writeHeader(w, http.StatusNoContent)

		return nil
	}

	content, err := json.Marshal(envelope(response.Data))
	if err != nil {
		return fmt.Errorf("orbel: the response cannot be JSON: %w", err)
	}

	w.Header().Set("Content-Type", "application/json")
	status := cmp.Or(response.Status, http.StatusOK)
	gzipped := negotiateGzip(w.Header(), r, len(content))

	if status == http.StatusOK && notModified(w, r, entityTag(content), gzipped) {
		return nil
	}

	if gzipped {
		content = compress(w.Header(), content)
	}

	response.writeHeader(w, status)
	writeContent(w, r, content)

	return nil
}

// writeContent writes the body, but to a HEAD request, which gets the headers of a GET without its body.
func writeContent(w http.ResponseWriter, r *http.Request, content []byte) {
	if r.Method != http.MethodHead {
		_, _ = w.Write(content)
	}
}
