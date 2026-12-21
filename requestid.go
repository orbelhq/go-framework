package orbel

import (
	"context"
	"crypto/rand"
	"net/http"
	"strings"
)

type requestIDKey struct{}

// RequestID is the id of the request, also sent in the X-Request-Id response header.
func (r *Request) RequestID() string {
	return requestID(r.Request)
}

func requestID(r *http.Request) string {
	id, _ := r.Context().Value(requestIDKey{}).(string)

	return id
}

// withRequestID gives the request its id: the X-Request-Id header of the client when it is valid, a new random id
// otherwise. Every response carries it.
func withRequestID(w http.ResponseWriter, r *http.Request) *http.Request {
	id := r.Header.Get("X-Request-Id")

	if !isValidRequestID(id) {
		id = rand.Text()
	}

	w.Header().Set("X-Request-Id", id)

	return r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id))
}

// requestIDAlphabet are the bytes of a request id that a client may give.
const requestIDAlphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._-"

// isValidRequestID tells whether a client may give the request id: up to 64 letters, digits, dots, underscores or
// dashes, so that it can go into a log line or a header as it is.
func isValidRequestID(id string) bool {
	return id != "" && len(id) <= 64 && strings.Trim(id, requestIDAlphabet) == ""
}
