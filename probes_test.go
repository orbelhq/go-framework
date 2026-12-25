package orbel_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/orbeltest"
)

func TestHealthAnswersOk(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/health"), status(http.StatusOK), body("data.status", "ok"), header("Cache-Control", "no-store"))
	want(t, client.Get("/health/"), status(http.StatusOK))
	want(t, client.Post("/health/", nil), status(http.StatusMethodNotAllowed))
}

func TestReadyAnswersWhileTheDatabaseDoes(t *testing.T) {
	client := orbeltest.New(t, api)
	want(t, client.Get("/ready"), status(http.StatusOK), body("data.status", "ok"),
		body("data.database", "read_write"), header("Cache-Control", "no-store"))

	if err := client.App().Close(); err != nil {
		t.Fatal(err)
	}

	want(t, client.Get("/ready"), status(http.StatusServiceUnavailable), body("detail", "The storage does not answer."))
	want(t, client.Get("/health"), status(http.StatusOK))
}

func TestAnEntryPointOfTheFrameworkIsRead(t *testing.T) {
	client := orbeltest.New(t, api)

	for _, path := range []string{"/health", "/ready"} {
		want(t, client.Post(path, nil), status(http.StatusMethodNotAllowed), header("Allow", "GET, HEAD, OPTIONS"))
		want(t, client.Send(bare(t, http.MethodOptions, path)), status(http.StatusNoContent),
			header("Allow", "GET, HEAD, OPTIONS"))
	}
}

func TestAnAPIIsReadyOnceWhatItsProjectChecksAnswers(t *testing.T) {
	var fault error

	client := orbeltest.New(t, func(app *orbel.App) {
		app.Checks(func(ctx context.Context) error { return ctx.Err() }, func(context.Context) error { return fault })
	})
	want(t, client.Get("/ready"), status(http.StatusOK))

	fault = errors.New("the queue of ada is down")

	want(t, client.Get("/ready"), status(http.StatusServiceUnavailable), header("Cache-Control", "no-store"),
		body("detail", "What the API needs does not answer."))
	want(t, client.Get("/health"), status(http.StatusOK))
}

func TestTheServerDoesNotStartWhileACheckFails(t *testing.T) {
	down := errors.New("the queue is down")
	app := built(t, func(app *orbel.App) { app.Checks(func(context.Context) error { return down }) })

	if err := app.Run(t.Context()); !errors.Is(err, down) {
		t.Errorf("Run() = %v, want the error of the check", err)
	}
}
