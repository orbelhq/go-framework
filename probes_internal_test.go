package orbel

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAnAPIWhoseDatabaseOnlyReadsStaysReadyAndSaysIt(t *testing.T) {
	var log bytes.Buffer

	app := newApp(t, func(cfg *Config) {
		cfg.DatabaseURL, cfg.Logger = "mysql://primary/shop", slog.New(slog.NewTextHandler(&log, nil))
	})

	const ready, readOnly = `200 {"data":{"status":"ok"}}`, `200 {"data":{"status":"ok","database":"read_only"}}`

	for i, want := range []string{ready, readOnly, readOnly, ready} {
		demoted.Store(want == readOnly)

		if got := readyAnswer(t, app); got != want {
			t.Errorf("GET /ready %d = %s, want %s", i, got, want)
		}
	}

	for _, change := range []string{"read_only=true", "read_only=false"} {
		if warnings := strings.Count(log.String(), change); warnings != 1 {
			t.Errorf("the log holds %s %d times, want once:\n%s", change, warnings, log.String())
		}
	}
}

// readyAnswer is the status and the body of GET /ready.
func readyAnswer(t *testing.T, app *App) string {
	t.Helper()

	recorder := httptest.NewRecorder()
	app.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ready", nil))

	return strings.TrimSpace(fmt.Sprintf("%d %s", recorder.Code, recorder.Body))
}
