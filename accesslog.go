package orbel

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"
)

// statusWriter remembers the status of the response, for the access log.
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

// accessLog writes one line per request at the debug level of the logger, with its method, path, status and
// duration. The query string is left out, as it can hold secrets. Below the debug level it costs nothing.
type accessLog struct {
	logger *slog.Logger
	next   func(w http.ResponseWriter, r *http.Request)
}

func (l accessLog) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	if !l.logger.Enabled(ctx, slog.LevelDebug) {
		l.next(w, r)

		return
	}

	start := time.Now()
	recorder := &statusWriter{ResponseWriter: w, status: http.StatusOK}
	l.next(recorder, r)
	l.logger.LogAttrs(ctx, slog.LevelDebug, "request", slog.String("method", r.Method),
		slog.String("path", r.URL.Path), slog.Int("status", recorder.status),
		slog.Duration("duration", time.Since(start).Round(time.Microsecond)))
}

// newLogger writes the logs of the level and above on the standard error.
func newLogger(level string) (*slog.Logger, error) {
	var lowest slog.Level

	if err := lowest.UnmarshalText([]byte(level)); err != nil {
		return nil, fmt.Errorf("orbel: unknown LOG_LEVEL %q: use debug, info, warn or error: %w", level, err)
	}

	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lowest})), nil
}
