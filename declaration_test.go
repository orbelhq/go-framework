package orbel_test

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func TestARouteThatCannotBeCalledPanicsWhenDeclared(t *testing.T) {
	cases := map[string]func(r *orbel.Router){
		"unclosed":      func(r *orbel.Router) { orbel.Get(r, "/users/{id", ok) },
		"unopened":      func(r *orbel.Router) { orbel.Get(r, "/users/id}", ok) },
		"empty":         func(r *orbel.Router) { orbel.Get(r, "/users/{}", ok) },
		"nested":        func(r *orbel.Router) { orbel.Get(r, "/users/{{id}}", ok) },
		"repeated":      func(r *orbel.Router) { orbel.Get(r, "/users/{id}/friends/{id}", ok) },
		"twice":         func(r *orbel.Router) { orbel.Get(r, "/users", ok); orbel.Get(r, "/users/", ok) },
		"same integers": func(r *orbel.Router) { orbel.Get(r, "/users/{id}", ok); orbel.Get(r, "/users/{user_id}", ok) },
	}

	for name, routes := range cases {
		t.Run(name, func(t *testing.T) {
			app := built(t, api)

			defer func() {
				if recover() == nil {
					t.Error("the declaration did not panic")
				}
			}()

			app.Version(9, func(r *orbel.Router, _ *orbel.App) { routes(r) })
		})
	}
}

func TestRoutesThatRequestsCanTellApartAreDeclared(t *testing.T) {
	client := orbeltest.New(t, func(cfg orbel.Config) (*orbel.App, error) {
		app, err := orbel.New(cfg)
		if err != nil {
			return nil, err
		}

		app.Version(9, func(r *orbel.Router, _ *orbel.App) {
			orbel.Get(r, "/users/{id}", ok)
			orbel.Get(r, "/users/{slug}", ok)
			orbel.Post(r, "/users/{id}", ok)
		})

		return app, nil
	})

	want(t, client.Get("/v9/users/ada"), http.StatusOK)
	want(t, client.Post("/v9/users/1", nil), http.StatusOK)
}

// failingReader fails as a client that cuts its connection in the middle of the body.
type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("connection reset by peer")
}

func TestABodyThatCannotBeReadAnswers400(t *testing.T) {
	app := built(t, api)
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/users", failingReader{})
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	app.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "could not be read") {
		t.Errorf("POST with a cut body = %d %s, want 400", recorder.Code, recorder.Body)
	}
}

func TestJSONFollowedByMoreAnswers400(t *testing.T) {
	app := built(t, api)

	for _, content := range []string{`{} {}`, `{"name":"Ada"} x`, `[1]`, `null`} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/users", strings.NewReader(content))
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()

		app.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusBadRequest {
			t.Errorf("POST %s = %d %s, want 400", content, recorder.Code, recorder.Body)
		}
	}
}

func TestThePanicOfAHandlerIsShownInDebugAndItsStackOnlyLogged(t *testing.T) {
	var log bytes.Buffer

	t.Setenv("APP_DEBUG", "true")
	t.Setenv("APP_ENV", "local")
	logged := configured(api, func(cfg *orbel.Config) { cfg.Logger = slog.New(slog.NewTextHandler(&log, nil)) })
	response := orbeltest.New(t, logged).Get("/v1/panic")

	want(t, response, http.StatusInternalServerError, body("detail", "panic: index out of range"))

	if !strings.Contains(log.String(), "stack=") || !strings.Contains(log.String(), "runtime/debug.Stack") {
		t.Errorf("log %q has no stack", log.String())
	}
}

func TestTheEntryPointsAnswerOnlyGetAndHead(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Request(http.MethodHead, "/health", nil), http.StatusOK)
	want(t, client.Post("/health", nil), http.StatusNotFound)
	want(t, client.Get("/docs"), http.StatusNotFound)
}

func TestTwoToolsOfTheSameNamePanicWhenDeclared(t *testing.T) {
	app := built(t, api)

	defer func() {
		if recover() == nil {
			t.Error("the second tool did not panic")
		}
	}()

	app.Version(9, func(r *orbel.Router, _ *orbel.App) {
		orbel.Get(r, "/users/{id}", ok).MCP()
		orbel.Get(r, "/users/id", ok).MCP()
	})
}
