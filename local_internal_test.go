package orbel

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestALocalAPIOnlyAnswersRequestsToLocalhost(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("APP_ENV", "local")
	t.Setenv("APP_DEBUG", "true")

	app, err := New()

	if err != nil {
		t.Fatal(err)
	}

	handler := app.server("127.0.0.1:8000").Handler

	for host, status := range map[string]int{
		"localhost:8000": http.StatusOK, "127.0.0.1:8000": http.StatusOK, "[::1]:8000": http.StatusOK,
		"LOCALHOST": http.StatusOK, "rebound.example:8000": http.StatusMisdirectedRequest, "10.0.0.2": 421,
	} {
		r := httptest.NewRequest("GET", "/health", nil)
		r.Host = host
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)

		if w.Code != status || status == 421 && !strings.Contains(w.Body.String(), "only answers on localhost") {
			t.Errorf("Host %s = %d %s, want %d", host, w.Code, w.Body, status)
		}
	}

	if app.server("0.0.0.0:8000").Handler != app {
		t.Error("an API on every network answers any Host")
	}

	if app.Debug = false; app.server("127.0.0.1:8000").Handler != app {
		t.Error("out of debug, a local proxy cannot forward its Host")
	}
}

func TestDebugOnEveryNetworkIsWarned(t *testing.T) {
	var logs bytes.Buffer

	app := &App{Debug: true, Log: slog.New(slog.NewTextHandler(&logs, nil))}
	app.server("0.0.0.0:8000")

	if !strings.Contains(logs.String(), "APP_DEBUG shows /docs") {
		t.Errorf("no warning: %s", logs.String())
	}
}
