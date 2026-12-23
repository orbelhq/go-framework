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

// accessLog writes one line per request at a level of the logger, with its method, path, status and duration. The query
// string is left out, as it can hold secrets. A line that the logger leaves out costs nothing.
type accessLog struct {
	logger *slog.Logger
	level  slog.Level
	next   func(w http.ResponseWriter, r *http.Request)
}

func (l accessLog) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	if !l.logger.Enabled(ctx, l.level) {
		l.next(w, r)

		return
	}

	start := time.Now()
	recorder := &statusWriter{ResponseWriter: w, status: http.StatusOK}
	l.next(recorder, r)
	l.logger.LogAttrs(ctx, l.level, "request", slog.String("method", r.Method),
		slog.String("path", r.URL.Path), slog.Int("status", recorder.status),
		slog.Duration("duration", time.Since(start).Round(time.Microsecond)))
}

// newLogger writes the logs of the level and above on the standard error.
func newLogger(level string) (*slog.Logger, error) {
	lowest, err := parseLevel("LOG_LEVEL", level)

	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lowest})), err
}

// parseLevel reads the level that a setting names.
func parseLevel(setting, name string) (slog.Level, error) {
	var level slog.Level

	if err := level.UnmarshalText([]byte(name)); err != nil {
		return 0, fmt.Errorf("orbel: unknown %s %q: use debug, info, warn or error: %w", setting, name, err)
	}

	return level, nil
}
