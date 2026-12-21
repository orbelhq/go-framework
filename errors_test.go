package orbel_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
	"github.com/orbelhq/go-framework/problem"
	"github.com/orbelhq/go-framework/store"
)

// Measure is the input of /v1/measures: a number of the query and a list of the body.
type Measure struct {
	Weight float64  `json:"weight"`
	Tags   []string `json:"tags"`
}

func TestAnInvalidUserIsRejectedWith422(t *testing.T) {
	client := orbeltest.New(t, api)

	want(
		t,
		client.Post("/v1/users", orbel.JSON{"email": "not-an-email"}),
		http.StatusUnprocessableEntity,
		header("Content-Type", "application/problem+json"),
		body("detail", "The request is invalid."),
		body("errors", map[string]any{
			"email": []string{"The email field must be a valid email address."},
			"name":  []string{"The name field is required."},
		}),
	)
}

func TestAnEmailIsUsedOnlyOnce(t *testing.T) {
	client := orbeltest.New(t, api)
	want(t, client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"}), http.StatusCreated)

	want(
		t,
		client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Other"}),
		http.StatusUnprocessableEntity,
		body("errors.email", []string{"The email field is already taken."}),
	)
	want(t, client.Patch("/v1/users/1", orbel.JSON{"email": "ada@example.com"}), http.StatusOK)
}

// TestUniqueLeavesOutOnlyTheResourceOfThePath checks that a route under /users/{id} that is not the user itself
// does not leave the user out of a unique rule.
func TestUniqueLeavesOutOnlyTheResourceOfThePath(t *testing.T) {
	client := orbeltest.New(t, renamingAPI)
	want(t, client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"}), http.StatusCreated)

	want(t, client.Post("/v1/users/1/aliases", orbel.JSON{"email": "ada@example.com"}),
		http.StatusUnprocessableEntity, body("errors.email", []string{"The email field is already taken."}))
}

// renamingAPI is the API of the users with a route under /users/{id} that checks a unique email.
func renamingAPI(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	app.Version(1, func(r *orbel.Router, app *orbel.App) {
		userRoutes(r, store.NewTable[User](app.Storage()))
		orbel.Post(r, "/users/{id}/aliases", func(*orbel.Request, UpdateParams) (orbel.None, error) {
			return orbel.None{}, nil
		})
	})

	return app, err
}

func TestErrorsAreProblemDetails(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/v1/conflict"), 409, body("title", "Conflict"), body("detail", "Taken."))
	want(t, client.Get("/v1/crash"), 500, body("detail", nil))
	want(t, client.Get("/v1/panic"), 500, body("detail", nil), header("X-Content-Type-Options", "nosniff"))
}

func TestDebugShowsTheMessageOfAnInternalError(t *testing.T) {
	t.Setenv("APP_DEBUG", "true")
	t.Setenv("APP_ENV", "local")
	client := orbeltest.New(t, api)

	want(t, client.Get("/v1/crash"), 500, body("detail", "database password leaked"))
	want(t, client.Get("/v1/panic"), 500, body("title", "Internal Server Error"))
}

func TestAnAbortedHandlerStillAbortsTheConnection(t *testing.T) {
	for _, abort := range []error{http.ErrAbortHandler, fmt.Errorf("client gone: %w", http.ErrAbortHandler)} {
		app := built(t, orbel.New)
		app.Version(1, func(r *orbel.Router, _ *orbel.App) {
			orbel.Get(r, "/abort", func(*orbel.Request, orbel.None) (any, error) { panic(abort) })
		})

		aborts(t, app)
	}
}

// aborts checks that GET /v1/abort panics with http.ErrAbortHandler, so that net/http stops the connection.
func aborts(t *testing.T, app *orbel.App) {
	t.Helper()

	defer func() {
		if got, _ := recover().(error); !errors.Is(got, http.ErrAbortHandler) {
			t.Errorf("recover() = %v, want http.ErrAbortHandler", got)
		}
	}()

	app.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), "GET", "/v1/abort", nil))
}

func TestAProblemIsAnError(t *testing.T) {
	if got := problem.New(409, "Taken.").Error(); got != "409 Conflict: Taken." {
		t.Errorf("Error() = %q", got)
	}
}

func TestAValueThatDoesNotFitItsFieldAnswers422(t *testing.T) {
	app := func(cfg orbel.Config) (*orbel.App, error) {
		app, err := orbel.New(cfg)
		if err != nil {
			return nil, err
		}

		app.Version(1, func(r *orbel.Router, _ *orbel.App) {
			measure := func(_ *orbel.Request, in Measure) (any, error) { return in, nil }

			orbel.Get(r, "/measures", measure)
			orbel.Post(r, "/measures", measure)
		})

		return app, nil
	}
	client := orbeltest.New(t, app)

	want(t, client.Get("/v1/measures?weight=Inf"), http.StatusUnprocessableEntity,
		body("errors.weight", []any{"The weight field must be a number."}))
	want(t, client.Get("/v1/measures?weight=-Inf"), http.StatusUnprocessableEntity)
	want(t, client.Post("/v1/measures", orbel.JSON{"tags": []any{"a", 1}}), http.StatusUnprocessableEntity,
		body("errors.tags", []any{"The tags field holds a value of the wrong type."}))
	want(t, client.Post("/v1/measures", orbel.JSON{"weight": 2.5, "tags": []any{"a"}}), http.StatusOK,
		body("data.weight", 2.5))
}

func TestAWriteThatAConstraintRefusesAnswers409(t *testing.T) {
	want(t, orbeltest.New(t, api).Get("/v1/taken"), http.StatusConflict,
		body("detail", "The data conflicts with a stored row, such as a value that must be unique."))
}

func TestTheCauseOfAServerProblemIsLoggedNotShown(t *testing.T) {
	var log bytes.Buffer

	logged := configured(api, func(cfg *orbel.Config) { cfg.Logger = slog.New(slog.NewTextHandler(&log, nil)) })
	client := orbeltest.New(t, func(cfg orbel.Config) (*orbel.App, error) {
		app, err := logged(cfg)
		if err != nil {
			return nil, err
		}

		app.Version(2, causedRoutes)

		return app, nil
	})

	response := client.Get("/v2/busy")
	want(t, response, http.StatusServiceUnavailable, header("Retry-After", "30"), body("detail", "Try again later."))
	want(t, client.Get("/v2/taken"), http.StatusConflict)

	if strings.Contains(string(response.Body), "disk") || !strings.Contains(log.String(), "the disk is full") ||
		strings.Contains(log.String(), "unique email") {
		t.Errorf("body %s, log %q", response.Body, log.String())
	}
}

// causedRoutes answer problems with a cause: a 503 whose cause is logged, a 409 whose cause is not.
func causedRoutes(r *orbel.Router, _ *orbel.App) {
	orbel.Get(r, "/busy", func(*orbel.Request, orbel.None) (any, error) {
		return nil, problem.New(http.StatusServiceUnavailable, "Try again later.").
			WithHeader("Retry-After", "30").WithCause(errors.New("the disk is full"))
	})
	orbel.Get(r, "/taken", func(*orbel.Request, orbel.None) (any, error) {
		return nil, problem.New(http.StatusConflict, "Taken.").WithCause(errors.New("unique email"))
	})
}
