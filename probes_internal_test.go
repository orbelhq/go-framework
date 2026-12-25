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

	for i, state := range []string{"read_write", "read_only", "read_only", "read_write"} {
		demoted.Store(state == "read_only")

		want := `200 {"data":{"status":"ok","database":"` + state + `"}}`
		if got := readyAnswer(t, app); got != want {
			t.Errorf("GET /ready %d = %s, want %s", i, got, want)
		}
	}

	if changes := strings.Count(log.String(), "level=WARN"); changes != 2 {
		t.Errorf("the log holds %d warnings, want one for each change:\n%s", changes, log.String())
	}
}

// readyAnswer is the status and the body of GET /ready.
func readyAnswer(t *testing.T, app *App) string {
	t.Helper()

	recorder := httptest.NewRecorder()
	app.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ready", nil))

	return strings.TrimSpace(fmt.Sprintf("%d %s", recorder.Code, recorder.Body))
}
