package orbel

import (
	"context"
	"crypto/rand"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
)

type requestIDKey struct{}

// traceKey is the key of the id of the trace that the request belongs to, in its context.
type traceKey struct{}

// RequestID is the id of the request, also sent in the X-Request-Id response header.
func (r *Request) RequestID() string {
	return requestID(r.Request)
}

func requestID(r *http.Request) string {
	id, _ := r.Context().Value(requestIDKey{}).(string)

	return id
}

// requestLogHandler adds the request_id, and the trace_id of a request that belongs to a trace, to each record logged
// with the context of a request, those of the application included: logger.InfoContext(r.Context(), ...).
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

	if trace, ok := ctx.Value(traceKey{}).(string); ok {
		record.AddAttrs(slog.String("trace_id", trace))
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

	ctx := context.WithValue(r.Context(), requestIDKey{}, id)
	if trace := traceID(r.Header.Values("traceparent")); trace != "" {
		ctx = context.WithValue(ctx, traceKey{}, trace)
	}

	return r.WithContext(ctx)
}

// traceparent is a version, a trace of 16 bytes, a parent of 8 and the flags (W3C Trace Context).
var traceparent = regexp.MustCompile(`^([0-9a-f]{2})-([0-9a-f]{32})-([0-9a-f]{16})-[0-9a-f]{2}(-|$)`)

// traceID is the trace that the traceparent headers of a request name, empty for none or for a wrong one: two headers,
// an id of zeros, the version ff, or a version 00 with something at its end.
func traceID(sent []string) string {
	parts := traceparent.FindStringSubmatch(strings.Join(sent, ", "))
	if parts == nil || isWrongVersion(parts[1], parts[4]) || isZeros(parts[2]) || isZeros(parts[3]) {
		return ""
	}

	return parts[2]
}

// isWrongVersion tells whether no version of traceparent has the number, or ends with more after the flags.
func isWrongVersion(number, more string) bool {
	return number == "ff" || number == "00" && more != ""
}

func isZeros(id string) bool {
	return strings.Trim(id, "0") == ""
}

// requestIDAlphabet are the bytes of a request id that a client may give.
const requestIDAlphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._-"

// isValidRequestID tells whether a client may give the request id: up to 64 letters, digits, dots, underscores or
// dashes, so that it can go into a log line or a header as it is.
func isValidRequestID(id string) bool {
	return id != "" && len(id) <= 64 && strings.Trim(id, requestIDAlphabet) == ""
}
