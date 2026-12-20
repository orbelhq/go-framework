package orbel_test

import (
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func withSessions(t *testing.T) func() (*orbel.App, error) {
	t.Setenv("CACHE_PATH", t.TempDir())

	return func() (*orbel.App, error) {
		app, err := orbel.New()

		if err != nil {
			return nil, err
		}

		app.Version(1, func(r *orbel.Router, app *orbel.App) {
			r.Post("/sessions", func(r *orbel.Request) (any, error) {
				session, err := app.Sessions.Start(r.Context(), orbel.JSON{"name": r.Input().String("name")})
				r.SetCookie(app.Sessions.Cookie(session))

				return orbel.JSON{"token": session.Token, "csrf": session.CSRF()}, err
			}).Rules(orbel.Rules{"name": "required|string"})
			r.Get("/me", func(r *orbel.Request) (any, error) {
				return r.Session().Data, nil
			}).RequireSession()
			r.Delete("/sessions", func(r *orbel.Request) (any, error) {
				r.SetCookie(app.Sessions.Cookie(nil))

				return nil, app.Sessions.End(r.Context(), r.Session().Token)
			}).RequireSession()
		})

		return app, nil
	}
}

func TestASessionStartsAnswersThenEnds(t *testing.T) {
	client := orbeltest.New(t, withSessions(t))
	started := client.Post("/v1/sessions", map[string]any{"name": "Ada"}).AssertCreated()
	token, _ := started.JSONPath("data.token").(string)

	client.Get("/v1/me", "Authorization", "Bearer "+token).AssertOK().AssertJSONPath("data.name", "Ada")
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

func TestTheSessionCookieNeedsTheCSRFTokenToChangeSomething(t *testing.T) {
	t.Setenv("SESSION_COOKIE", "true")
	client := orbeltest.New(t, withSessions(t))
	started := client.Post("/v1/sessions", map[string]any{"name": "Ada"})
	token, _ := started.JSONPath("data.token").(string)
	csrf, _ := started.JSONPath("data.csrf").(string)
	cookie := started.Recorder.Header().Get("Set-Cookie")

	if cookie != "orbel_session="+token+"; Path=/; Max-Age=7200; HttpOnly; Secure; SameSite=Lax" {
		t.Errorf("Set-Cookie = %q", cookie)
	}

	client.Get("/v1/me", "Cookie", "orbel_session="+token).AssertOK().AssertJSONPath("data.name", "Ada")
	client.Delete("/v1/sessions", "Cookie", "orbel_session="+token).
		AssertStatus(403).
		AssertJSONPath("detail", "The X-CSRF-Token header is missing or does not match the session.")
	client.Delete("/v1/sessions", "Cookie", "orbel_session="+token, "X-CSRF-Token", "wrong").AssertStatus(403)
	ended := client.Delete("/v1/sessions", "Cookie", "orbel_session="+token, "X-CSRF-Token", csrf).AssertNoContent()

	logout := "orbel_session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax"

	if got := ended.Recorder.Header().Get("Set-Cookie"); got != logout {
		t.Errorf("logout Set-Cookie = %q", got)
	}
}

func TestTheSessionCookieIsIgnoredWhenCookiesAreOff(t *testing.T) {
	client := orbeltest.New(t, withSessions(t))
	token, _ := client.Post("/v1/sessions", map[string]any{"name": "Ada"}).JSONPath("data.token").(string)

	client.Get("/v1/me", "Cookie", "orbel_session="+token).AssertStatus(401)
}

func TestTheCSRFTokenIsTheHMACOfTheSessionToken(t *testing.T) {
	// hash_hmac('sha256', 'csrf', 'token') in PHP.
	want := "16542119ff1d76836cd5e8555198888e4f224c7c480a5955ecb23c305cc9a0e0"

	if got := (&orbel.Session{Token: "token"}).CSRF(); got != want {
		t.Errorf("CSRF() = %s", got)
	}
}
