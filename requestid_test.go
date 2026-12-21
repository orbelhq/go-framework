package orbel_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func TestEveryResponseCarriesARequestID(t *testing.T) {
	client := orbeltest.New(t, func(cfg orbel.Config) (*orbel.App, error) {
		app, err := orbel.New(cfg)
		if err != nil {
			return nil, err
		}

		app.Version(1, func(r *orbel.Router, _ *orbel.App) {
			orbel.Get(r, "/whoami", func(r *orbel.Request, _ orbel.None) (any, error) {
				return orbel.JSON{"id": r.RequestID()}, nil
			})
		})

		return app, nil
	})

	given := client.Get("/v1/whoami", "X-Request-Id", "abc-123")
	want(t, given, http.StatusOK, header("X-Request-Id", "abc-123"), header("X-Content-Type-Options", "nosniff"))
	want(t, given, 0, body("data.id", "abc-123"))

	for _, response := range []*orbeltest.Response{
		client.Get("/health", "X-Request-Id", "no spaces allowed"),
		client.Get("/v1/missing"),
	} {
		if id := response.Header.Get("X-Request-Id"); !regexp.MustCompile(`^[A-Z2-7]{26}$`).MatchString(id) {
			t.Errorf("X-Request-Id = %q, want 26 base32 characters", id)
		}
	}
}

// loggedAPI is the API of the tests, logging in text to log.
func loggedAPI(log *bytes.Buffer) func(cfg orbel.Config) (*orbel.App, error) {
	return configured(api, func(cfg *orbel.Config) { cfg.Logger = slog.New(slog.NewTextHandler(log, nil)) })
}

func TestTheDebugLevelLogsOneLinePerRequest(t *testing.T) {
	var log bytes.Buffer

	client := orbeltest.New(t, configured(api, func(cfg *orbel.Config) {
		cfg.Logger = slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}))

	want(t, client.Get("/v1/users?name=secret", "X-Request-Id", "abc-123"), http.StatusOK)
	want(t, client.Get("/v1/missing"), http.StatusNotFound)

	lines := strings.Split(strings.TrimSpace(log.String()), "\n")
	want := []string{"method=GET path=/v1/users status=200", "path=/v1/missing status=404"}

	for i, line := range lines {
		if i >= len(want) || !strings.Contains(line, want[i]) || strings.Contains(line, "secret") {
			t.Errorf("log line %d = %q, want %q without the query string", i, line, want[min(i, len(want)-1)])
		}
	}

	if len(lines) != 2 || !strings.Contains(lines[0], "request_id=abc-123") {
		t.Errorf("log = %q, want two lines and request_id=abc-123", log.String())
	}
}

func TestTheInfoLevelLogsNoRequest(t *testing.T) {
	t.Setenv("APP_DEBUG", "true")
	t.Setenv("APP_ENV", "local")

	var log bytes.Buffer

	want(t, orbeltest.New(t, loggedAPI(&log)).Get("/v1/users"), http.StatusOK)

	if log.Len() != 0 {
		t.Errorf("log = %q, want nothing below the debug level", log.String())
	}
}

func TestARequestIDHoldsSafeBytesOnly(t *testing.T) {
	client := orbeltest.New(t, api)

	for id, kept := range map[string]bool{
		"Abc.9_z-Z": true, strings.Repeat("a", 64): true, strings.Repeat("a", 65): false, "a/b": false, "é": false,
		"a b": false,
	} {
		got := client.Get("/health", "X-Request-Id", id).Header.Get("X-Request-Id")

		if (got == id) != kept {
			t.Errorf("X-Request-Id %q gives %q, kept = %v", id, got, kept)
		}
	}
}
