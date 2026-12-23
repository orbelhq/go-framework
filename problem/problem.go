// Package problem holds the error a handler returns to answer with an HTTP status. Orbel renders it as
// application/problem+json (RFC 9457).
package problem

import (
	"cmp"
	"fmt"
	"maps"
	"net/http"
)

// MediaType is the type of a problem document.
const MediaType = "application/problem+json"

// Error is an HTTP error: its status, its type and its title, a detail for the client, extra members, headers, and the
// cause that the API logs when the status is 500 or more, never shown to the client. The With methods change the error
// they are called on: build one for each response, never one that requests share in a package variable.
type Error struct {
	Status int
	// Type is the URI that names the problem, such as https://example.com/problems/order-closed: about:blank by default.
	Type string
	// Title says what the problem is in a few words: the reason phrase of the status by default.
	Title      string
	Detail     string
	Extensions map[string]any
	Header     http.Header
	Cause      error
}

// New returns an error that answers with the status and the detail: problem.New(409, "The email is taken.").
func New(status int, detail string) *Error {
	return &Error{Status: status, Detail: detail}
}

func (e *Error) Error() string {
	return fmt.Sprintf("%d %s: %s", e.Status, http.StatusText(e.Status), e.Detail)
}

// Unwrap is the cause of the error, for errors.Is and errors.As.
func (e *Error) Unwrap() error {
	return e.Cause
}

// WithType names the problem, for a client that tells several of one status apart:
// problem.New(409, "Order 7 is paid.").WithType("https://example.com/problems/order-closed", "The order is closed").
func (e *Error) WithType(uri, title string) *Error {
	e.Type, e.Title = uri, title

	return e
}

// WithHeader adds a header to the response and returns the error:
// problem.New(401, "Sign in first.").WithHeader("WWW-Authenticate", "Bearer").
func (e *Error) WithHeader(name, value string) *Error {
	if e.Header == nil {
		e.Header = http.Header{}
	}

	e.Header.Add(name, value)

	return e
}

// WithExtension adds a member to the problem document and returns the error:
// problem.New(422, "The data is invalid.").WithExtension("errors", errs).
func (e *Error) WithExtension(name string, value any) *Error {
	if e.Extensions == nil {
		e.Extensions = map[string]any{}
	}

	e.Extensions[name] = value

	return e
}

// WithCause keeps the error behind the problem, which the API logs for a status of 500 or more, and returns it.
func (e *Error) WithCause(cause error) *Error {
	e.Cause = cause

	return e
}

// Document is the problem document: the extensions, then type, title, status and detail, which no extension can
// replace. The API adds its instance, the id of the request, unless an extension names one.
func (e *Error) Document() map[string]any {
	document := maps.Clone(e.Extensions)

	if document == nil {
		document = map[string]any{}
	}

	document["type"] = cmp.Or(e.Type, "about:blank")
	document["title"] = cmp.Or(e.Title, title(e.Status))
	document["status"] = e.Status

	if e.Detail != "" {
		document["detail"] = e.Detail
	} else {
		delete(document, "detail")
	}

	return document
}

// titles are the reason phrases of RFC 9110 that net/http still writes as RFC 7231 did.
var titles = map[int]string{
	http.StatusRequestEntityTooLarge:        "Content Too Large",
	http.StatusRequestURITooLong:            "URI Too Long",
	http.StatusRequestedRangeNotSatisfiable: "Range Not Satisfiable",
	http.StatusUnprocessableEntity:          "Unprocessable Content",
}

// title is the reason phrase of a status in RFC 9110: "Content Too Large" for 413, "Unprocessable Content" for 422.
func title(status int) string {
	if title, ok := titles[status]; ok {
		return title
	}

	if text := http.StatusText(status); text != "" {
		return text
	}

	return "Error"
}
