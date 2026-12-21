// Package problem holds the error a handler returns to answer with an HTTP status. Orbel renders it as
// application/problem+json (RFC 9457).
package problem

import (
	"fmt"
	"net/http"
)

// Error is an HTTP error: its status, a detail for the client, extra members and headers.
type Error struct {
	Status     int
	Detail     string
	Extensions map[string]any
	Headers    map[string]string
}

// New returns an error that answers with the status and the detail: problem.New(409, "The email is taken.").
func New(status int, detail string) *Error {
	return &Error{Status: status, Detail: detail}
}

// Newf is New with a format: problem.Newf(404, "User %d does not exist.", id).
func Newf(status int, format string, args ...any) *Error {
	return New(status, fmt.Sprintf(format, args...))
}

func (e *Error) Error() string {
	return fmt.Sprintf("%d %s: %s", e.Status, http.StatusText(e.Status), e.Detail)
}

// Body is the problem document: type, title, status, detail and the extensions.
func (e *Error) Body() map[string]any {
	body := map[string]any{"type": "about:blank", "title": Title(e.Status), "status": e.Status}

	if e.Detail != "" {
		body["detail"] = e.Detail
	}

	for name, value := range e.Extensions {
		body[name] = value
	}

	return body
}

// titles are the reason phrases of RFC 9110 that net/http still writes as RFC 7231 did.
var titles = map[int]string{
	http.StatusRequestEntityTooLarge:        "Content Too Large",
	http.StatusRequestURITooLong:            "URI Too Long",
	http.StatusRequestedRangeNotSatisfiable: "Range Not Satisfiable",
	http.StatusUnprocessableEntity:          "Unprocessable Content",
}

// Title is the reason phrase of a status in RFC 9110: "Content Too Large" for 413, "Unprocessable Content" for 422.
func Title(status int) string {
	if title, ok := titles[status]; ok {
		return title
	}

	if text := http.StatusText(status); text != "" {
		return text
	}

	return "Error"
}
