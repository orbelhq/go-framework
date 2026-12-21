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
		r.Post("/notes", func(r *orbel.Request) (any, error) {
			return orbel.Created(r.Location(7), orbel.JSON{"id": 7}), nil
		})
		r.Post("/jobs", func(*orbel.Request) (any, error) {
			return orbel.Response{Status: http.StatusAccepted, Data: orbel.JSON{"queued": true}}, nil
		})
		r.Put("/flags", func(*orbel.Request) (any, error) {
			return (*orbel.Response)(nil), nil
		})
		r.Post("/logout", func(*orbel.Request) (any, error) {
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
	r.Get("/ratio", func(*orbel.Request) (any, error) {
		return orbel.Created("/v1/ratio", orbel.JSON{"value": math.Inf(1)}).WithCookie(&http.Cookie{
			Name: "a", Value: "1", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
		}), nil
	})
	r.Patch("/ratio", func(r *orbel.Request) (any, error) {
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
