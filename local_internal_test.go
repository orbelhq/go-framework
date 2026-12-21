package orbel

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// newApp is the API of the configuration, which change modifies first.
func newApp(t *testing.T, change func(cfg *Config)) *App {
	t.Helper()

	cfg := Config{
		StoragePath: t.TempDir(), CachePath: t.TempDir(), UploadPath: t.TempDir(),
		SessionLifetime: time.Hour, Logger: slog.New(slog.DiscardHandler),
	}
	change(&cfg)

	app, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	return app
}

// localDebugApp is an API in debug on a developer machine.
func localDebugApp(t *testing.T) *App {
	t.Helper()

	return newApp(t, func(cfg *Config) { cfg.Debug = true })
}

func TestALocalAPIOnlyAnswersRequestsToLocalhost(t *testing.T) {
	handler := localDebugApp(t).server("127.0.0.1:8000").Handler

	for host, status := range map[string]int{
		"localhost:8000": http.StatusOK, "127.0.0.1:8000": http.StatusOK, "[::1]:8000": http.StatusOK,
		"LOCALHOST": http.StatusOK, "rebound.example:8000": http.StatusMisdirectedRequest, "10.0.0.2": 421,
	} {
		answersHost(t, handler, host, status)
	}
}

// answersHost fails the test unless the handler answers the status to a request to the host, and tells why it
// refuses one with 421.
func answersHost(t *testing.T, handler http.Handler, host string, status int) {
	t.Helper()

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health", nil)
	r.Host = host
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)

	why := map[bool]string{true: "only answers on localhost"}[status == http.StatusMisdirectedRequest]
	if w.Code != status || !strings.Contains(w.Body.String(), why) {
		t.Errorf("Host %s = %d %s, want %d", host, w.Code, w.Body, status)
	}
}

func TestOnlyALocalAPIInDebugChecksTheHost(t *testing.T) {
	app := localDebugApp(t)

	if app.server("0.0.0.0:8000").Handler != app {
		t.Error("an API on every network answers any Host")
	}

	if app := newApp(t, func(*Config) {}); app.server("127.0.0.1:8000").Handler != app {
		t.Error("out of debug, a local proxy cannot forward its Host")
	}
}

func TestDebugOnEveryNetworkIsWarned(t *testing.T) {
	var logs bytes.Buffer

	newApp(t, func(cfg *Config) {
		cfg.Debug, cfg.Logger = true, slog.New(slog.NewTextHandler(&logs, nil))
	}).server("0.0.0.0:8000")

	if !strings.Contains(logs.String(), "(APP_DEBUG) shows /docs") {
		t.Errorf("no warning: %s", logs.String())
	}
}
