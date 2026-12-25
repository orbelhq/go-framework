package orbel

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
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

// newLogger writes the logs of the level and above: text for a person, or json, an object per line for a collector,
// with its time in UTC.
func newLogger(output io.Writer, level, format string) (*slog.Logger, error) {
	lowest, err := parseLevel("LOG_LEVEL", level)

	switch format {
	case "text":
		return slog.New(slog.NewTextHandler(output, &slog.HandlerOptions{Level: lowest})), err
	case "json":
		return slog.New(slog.NewJSONHandler(output, &slog.HandlerOptions{Level: lowest, ReplaceAttr: inUTC})), err
	default:
		return nil, errors.Join(err, fmt.Errorf("orbel: unknown LOG_FORMAT %q: use text or json", format))
	}
}

// inUTC writes the time of a line in UTC; slog writes it in the time zone of the machine. An attribute of the project
// may have the same name, whatever its value.
func inUTC(groups []string, attr slog.Attr) slog.Attr {
	if len(groups) == 0 && attr.Key == slog.TimeKey && attr.Value.Kind() == slog.KindTime {
		attr.Value = slog.TimeValue(attr.Value.Time().UTC())
	}

	return attr
}

// parseLevel reads the level that a setting names.
func parseLevel(setting, name string) (slog.Level, error) {
	var level slog.Level

	if err := level.UnmarshalText([]byte(name)); err != nil {
		return 0, fmt.Errorf("orbel: unknown %s %q: use debug, info, warn or error: %w", setting, name, err)
	}

	return level, nil
}
