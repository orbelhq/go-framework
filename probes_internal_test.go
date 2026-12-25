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

	wantOnce(t, log.String(), "read_only=true")
	wantOnce(t, log.String(), "read_only=false")
}

// wantOnce checks that the log holds the text once.
func wantOnce(t *testing.T, log, text string) {
	t.Helper()

	if times := strings.Count(log, text); times != 1 {
		t.Errorf("the log holds %s %d times, want once:\n%s", text, times, log)
	}
}

// readyAnswer is the status and the body of GET /ready.
func readyAnswer(t *testing.T, app *App) string {
	t.Helper()

	recorder := httptest.NewRecorder()
	app.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ready", nil))

	return strings.TrimSpace(fmt.Sprintf("%d %s", recorder.Code, recorder.Body))
}
