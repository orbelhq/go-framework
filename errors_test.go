package orbel_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
	"github.com/orbelhq/go-framework/problem"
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

func TestErrorsAreProblemDetails(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/v1/conflict"), 409, body("title", "Conflict"), body("detail", "Taken."))
	want(t, client.Get("/v1/crash"), 500, body("detail", nil))
	want(t, client.Get("/v1/panic"), 500, body("detail", nil), header("X-Content-Type-Options", "nosniff"))
}

func TestReadingAnInputTheRouteDoesNotDeclareIsAnError(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/v1/wrong-input"), http.StatusInternalServerError)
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
			r.Get("/abort", func(*orbel.Request) (any, error) { panic(abort) })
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
			measure := func(r *orbel.Request) (any, error) { return orbel.Input[Measure](r), nil }

			r.Get("/measures", measure).Input(Measure{})
			r.Post("/measures", measure).Input(Measure{})
		})

		return app, nil
	}
	client := orbeltest.New(t, app)

	want(t, client.Get("/v1/measures?weight=Inf"), http.StatusUnprocessableEntity,
		body("errors.weight", []any{"The weight field must be a number."}))
	want(t, client.Get("/v1/measures?weight=-Inf"), http.StatusUnprocessableEntity)
	want(t, client.Post("/v1/measures", orbel.JSON{"tags": []any{"a", 1}}), http.StatusUnprocessableEntity,
		body("errors.tags", []any{"The tags field holds a value of the wrong type."}))
	want(t, client.Post("/v1/measures", orbel.JSON{"weight": 2.5, "tags": []any{"a"}}), http.StatusCreated,
		body("data.weight", 2.5))
}

func TestAWriteThatAConstraintRefusesAnswers409(t *testing.T) {
	want(t, orbeltest.New(t, api).Get("/v1/taken"), http.StatusConflict,
		body("detail", "The data conflicts with a stored row, such as a value that must be unique."))
}
