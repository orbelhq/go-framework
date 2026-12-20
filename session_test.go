package orbel_test

import (
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func withSessions(t *testing.T) func() *orbel.App {
	t.Setenv("CACHE_PATH", t.TempDir())

	return func() *orbel.App {
		app := orbel.New()
		app.Version(1, func(r *orbel.Router, app *orbel.App) {
			r.Post("/sessions", func(r *orbel.Request) (any, error) {
				session, err := app.Sessions.Start(orbel.JSON{"name": r.Input().String("name")})

				return orbel.JSON{"token": session.Token}, err
			}).Rules(orbel.Rules{"name": "required|string"})
			r.Get("/me", func(r *orbel.Request) (any, error) {
				return r.Session().Data, nil
			}).RequireSession()
			r.Delete("/sessions", func(r *orbel.Request) (any, error) {
				return nil, app.Sessions.End(r.Session().Token)
			}).RequireSession()
		})

		return app
	}
}

func TestASessionStartsAnswersThenEnds(t *testing.T) {
	client := orbeltest.New(t, withSessions(t))
	started := client.Post("/v1/sessions", map[string]any{"name": "Ada"}).AssertCreated()
	token, _ := started.JSONPath("data.token").(string)

	client.Get("/v1/me", "Authorization", "Bearer "+token).AssertOk().AssertJSONPath("data.name", "Ada")
	client.Delete("/v1/sessions", "Authorization", "bearer "+token).AssertNoContent()
	client.Get("/v1/me", "Authorization", "Bearer "+token).AssertStatus(401).
		AssertJSONPath("detail", "The token is invalid or expired.")
}

func TestARouteWithASessionAnswers401WithoutToken(t *testing.T) {
	client := orbeltest.New(t, withSessions(t))

	client.Get("/v1/me").AssertStatus(401).AssertHeader("WWW-Authenticate", "Bearer").
		AssertJSONPath("detail", "A bearer token is required.")
	client.Get("/v1/me", "Authorization", "Basic YWRhOnNlY3JldA==").AssertStatus(401)
}
