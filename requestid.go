package orbel

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"regexp"
	"time"
)

// safeID is a request id a client may give: up to 64 letters, digits, dots, underscores or dashes.
var safeID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

type requestIDKey struct{}

// RequestID is the id of the request, also sent in the X-Request-Id response header.
func (r *Request) RequestID() string {
	return requestID(r.Request)
}

func requestID(r *http.Request) string {
	id, _ := r.Context().Value(requestIDKey{}).(string)

	return id
}

// withRequestID gives the request its id: the X-Request-Id header of the client when it is safe, a new random id
// otherwise. Every response carries it.
func withRequestID(w http.ResponseWriter, r *http.Request) *http.Request {
	id := r.Header.Get("X-Request-Id")

	if !safeID.MatchString(id) {
		id = hex.EncodeToString(randomBytes(8))
	}

	w.Header().Set("X-Request-Id", id)

	return r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id))
}

// statusWriter remembers the status of the response, for the request log.
type statusWriter struct {
	http.ResponseWriter

	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// logRequest writes one line per request in debug, with its method, path, status, duration and id. The query
// string is left out, as it can hold secrets.
func (a *App) logRequest(w http.ResponseWriter, r *http.Request, serve http.HandlerFunc) {
	if !a.config.Debug {
		serve(w, r)

		return
	}

	start := time.Now()
	recorder := &statusWriter{ResponseWriter: w, status: http.StatusOK}
	serve(recorder, r)
	a.config.Logger.Info("request", slog.String("method", r.Method), slog.String("path", r.URL.Path),
		slog.Int("status", recorder.status), slog.Duration("duration", time.Since(start).Round(time.Microsecond)),
		slog.String("request_id", requestID(r)))
}

func randomBytes(n int) []byte {
	bytes := make([]byte, n)
	_, _ = rand.Read(bytes)

	return bytes
}
