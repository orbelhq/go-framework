package orbel

import (
	"context"
	"crypto/rand"
	"log/slog"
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

// requestLogHandler adds the request_id to each record logged with the context of a request, those of the
// application included: logger.InfoContext(r.Context(), ...).
type requestLogHandler struct {
	slog.Handler
}

// withRequestIDs is the logger whose records carry the id of their request; a logger that has it already is
// returned as it is.
func withRequestIDs(logger *slog.Logger) *slog.Logger {
	if _, ok := logger.Handler().(requestLogHandler); ok {
		return logger
	}

	return slog.New(requestLogHandler{logger.Handler()})
}

// Handle implements slog.Handler.
func (h requestLogHandler) Handle(ctx context.Context, record slog.Record) error {
	if id, ok := ctx.Value(requestIDKey{}).(string); ok {
		record = record.Clone()
		record.AddAttrs(slog.String("request_id", id))
	}

	return h.Handler.Handle(ctx, record)
}

// WithAttrs implements slog.Handler: a logger made with With keeps the request ids.
func (h requestLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return requestLogHandler{h.Handler.WithAttrs(attrs)}
}

// WithGroup implements slog.Handler: a logger made with WithGroup keeps the request ids, inside its group.
func (h requestLogHandler) WithGroup(name string) slog.Handler {
	return requestLogHandler{h.Handler.WithGroup(name)}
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
