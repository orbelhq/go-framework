package orbel_test

import (
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/orbeltest"
)

// frozen is a handler whose query a frozen database never answers: it ends with its context.
func frozen(r *orbel.Request, _ orbel.None) (orbel.None, error) {
	<-r.Context().Done()

	return orbel.None{}, r.Context().Err()
}

func TestARequestThatAFrozenDatabaseHoldsAnswers503BeforeWriteCutsIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) { answersAfter(t, 30*time.Second, 28*time.Second) })
	synctest.Test(t, func(t *testing.T) { answersAfter(t, 3*time.Second, 1500*time.Millisecond) })
}

// answersAfter fails the test unless a held request answers its 503 after the limit, with Timeouts.Write at write.
func answersAfter(t *testing.T, write, limit time.Duration) {
	t.Helper()

	client := orbeltest.New(t, func(app *orbel.App) {
		app.Handle(http.MethodGet, "/events", http.HandlerFunc(unbounded))
		app.Version(1, orbel.Routes{orbel.Post("/orders", frozen)})
	}, func(cfg *orbel.Config) { cfg.Timeouts.Write = write })
	start := time.Now()
	answer := client.Post("/v1/orders", nil)

	want(t, answer, status(http.StatusServiceUnavailable), header("Retry-After", ""))

	if waited := time.Since(start); waited != limit || !strings.Contains(string(answer.Body), "Read what is stored") {
		t.Errorf("answered after %s, %s; want %s", waited, answer.Body, limit)
	}
}

// panicsLate is a handler with a bug, which shows once its context ended.
func panicsLate(r *orbel.Request, _ orbel.None) (orbel.None, error) {
	<-r.Context().Done()
	panic("a bug")
}

func TestAPanicPastTheDeadlineIsStillAnErrorOfTheServer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := orbeltest.New(t, func(app *orbel.App) {
			app.Version(1, orbel.Routes{orbel.Get("/orders", panicsLate)})
		})

		want(t, client.Get("/v1/orders"), status(http.StatusInternalServerError))
	})
}

// asksDatabase is a middleware of the application whose query a frozen database never answers.
func asksDatabase(http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		w.WriteHeader(http.StatusGatewayTimeout)
	})
}

func TestAMiddlewareOfTheApplicationHasTheDeadlineToo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := orbeltest.New(t, func(app *orbel.App) {
			app.Use(asksDatabase)
			app.Version(1, orbel.Routes{orbel.Get("/a", ok).MCP()})
		})

		want(t, client.Get("/v1/a"), status(http.StatusGatewayTimeout))
		want(t, client.Post("/mcp", nil), status(http.StatusGatewayTimeout))
	})
}

// unbounded answers 200 when its context has no deadline.
func unbounded(w http.ResponseWriter, r *http.Request) {
	if _, bounded := r.Context().Deadline(); bounded {
		w.WriteHeader(http.StatusInternalServerError)
	}
}

func TestAStandardHandlerHasTheDeadlineThatItAsksFor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := orbeltest.New(t, func(app *orbel.App) {
			app.Handle(http.MethodPost, "/hooks", asksDatabase(nil)).Deadline()
		})
		start := time.Now()

		want(t, client.Post("/hooks", nil), status(http.StatusGatewayTimeout))

		if waited := time.Since(start); waited != 58*time.Second {
			t.Errorf("answered after %s, want 58s", waited)
		}
	})
}

func TestAStandardHandlerHasNoDeadline(t *testing.T) {
	client := orbeltest.New(t, func(app *orbel.App) {
		app.Handle(http.MethodGet, "/events", http.HandlerFunc(unbounded))
		app.Version(1, orbel.Routes{orbel.Get("/a", ok)})
	})

	want(t, client.Get("/events"), status(http.StatusOK))
	want(t, client.Post("/events", nil), status(http.StatusMethodNotAllowed))
	want(t, client.Get("/nowhere"), status(http.StatusNotFound))
}
