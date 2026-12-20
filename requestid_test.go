package orbel_test

import (
	"bytes"
	"log/slog"
	"regexp"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func TestEveryResponseCarriesARequestID(t *testing.T) {
	client := orbeltest.New(t, func() (*orbel.App, error) {
		app, err := orbel.New()

		if err != nil {
			return nil, err
		}

		app.Version(1, func(r *orbel.Router, _ *orbel.App) {
			r.Get("/whoami", func(r *orbel.Request) (any, error) { return orbel.JSON{"id": r.RequestID()}, nil })
		})

		return app, nil
	})

	given := client.Get("/v1/whoami", "X-Request-Id", "abc-123").AssertOK().
		AssertHeader("X-Request-Id", "abc-123").AssertHeader("X-Content-Type-Options", "nosniff")
	given.AssertJSONPath("data.id", "abc-123")

	for _, response := range []*orbeltest.Response{
		client.Get("/health", "X-Request-Id", "no spaces allowed"),
		client.Get("/v1/missing"),
	} {
		if id := response.Recorder.Header().Get("X-Request-Id"); !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(id) {
			t.Errorf("X-Request-Id = %q, want 16 hexadecimal characters", id)
		}
	}
}

func TestDebugLogsOneLinePerRequest(t *testing.T) {
	t.Setenv("APP_DEBUG", "true")
	t.Setenv("APP_ENV", "local")

	var log bytes.Buffer

	client := orbeltest.New(t, func() (*orbel.App, error) {
		app, err := api()

		if err != nil {
			return nil, err
		}

		app.Log = slog.New(slog.NewTextHandler(&log, nil))

		return app, nil
	})

	client.Get("/v1/users?name=secret", "X-Request-Id", "abc-123").AssertOK()
	client.Get("/v1/missing").AssertNotFound()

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
