package orbel_test

import (
	"math"
	"net/http"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

// responses answers with each shape of Response.
func responses(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		orbel.Post(r, "/notes", func(r *orbel.Request, _ orbel.None) (any, error) {
			return orbel.Created(r.Location(7), orbel.JSON{"id": 7}), nil
		})
		orbel.Post(r, "/jobs", func(*orbel.Request, orbel.None) (any, error) {
			return orbel.Response{Status: http.StatusAccepted, Body: orbel.JSON{"queued": true}}, nil
		})
		orbel.Put(r, "/flags", func(*orbel.Request, orbel.None) (any, error) {
			return (*orbel.Response)(nil), nil
		})
		orbel.Post(r, "/logout", func(*orbel.Request, orbel.None) (any, error) {
			cookie := &http.Cookie{
				Name: "seen", Value: "1", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
			}

			return (&orbel.Response{Status: http.StatusResetContent}).WithCookie(cookie), nil
		})
		ratioRoutes(r)
	})

	return app, nil
}

// ratioRoutes answer a value that encoding/json cannot encode.
func ratioRoutes(r *orbel.Router) {
	orbel.Get(r, "/ratio", func(*orbel.Request, orbel.None) (any, error) {
		return orbel.Created("/v1/ratio", orbel.JSON{"value": math.Inf(1)}).WithCookie(&http.Cookie{
			Name: "a", Value: "1", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
		}), nil
	})
	orbel.Patch(r, "/ratio", func(r *orbel.Request, _ orbel.None) (any, error) {
		return nil, r.CheckPrecondition(orbel.JSON{"value": math.Inf(1)})
	})
}

func TestCreatedAnswers201WithItsLocation(t *testing.T) {
	client := orbeltest.New(t, responses)

	want(t, client.Post("/v1/notes", nil), http.StatusCreated, header("Location", "/v1/notes/7"), body("data.id", 7))
	// The version chosen by Accept-Version is in the Location too.
	want(t, client.Post("/notes", nil, "Accept-Version", "1"), http.StatusCreated, header("Location", "/v1/notes/7"))
}

func TestAResponseChoosesItsStatusAndHeaders(t *testing.T) {
	client := orbeltest.New(t, responses)

	want(t, client.Post("/v1/jobs", nil), http.StatusAccepted, body("data.queued", true))
	want(t, client.Put("/v1/flags", nil), http.StatusNoContent)
	want(t, client.Post("/v1/logout", nil), http.StatusResetContent,
		header("Set-Cookie", "seen=1; Path=/; HttpOnly; Secure; SameSite=Lax"), header("Cache-Control", "no-store"))
}

func TestAResponseThatJSONCannotEncodeSetsNoneOfItsHeaders(t *testing.T) {
	res := orbeltest.New(t, responses).Get("/v1/ratio")

	want(t, res, http.StatusInternalServerError, header("Location", ""), header("Set-Cookie", ""),
		header("Content-Type", "application/problem+json"))
}
