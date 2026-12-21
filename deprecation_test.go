package orbel_test

import (
	"net/http"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func TestADeprecatedVersionAnnouncesItsSunset(t *testing.T) {
	client := orbeltest.New(t, func(cfg orbel.Config) (*orbel.App, error) {
		app, err := api(cfg)
		if err != nil {
			return nil, err
		}

		app.Version(2, func(r *orbel.Router, _ *orbel.App) {
			orbel.Get(r, "/ping", func(*orbel.Request, orbel.None) (any, error) { return orbel.JSON{"pong": true}, nil })
		})
		app.Deprecate(1, day(2026, time.December, 20), day(2027, time.July, 1))

		return app, nil
	})

	want(
		t,
		client.Get("/v1/users"),
		http.StatusOK,
		header("Deprecation", "@1797724800"),
		header("Sunset", "Thu, 01 Jul 2027 00:00:00 GMT"),
	)
	want(t, client.Get("/v1/users/99"), http.StatusNotFound, header("Deprecation", "@1797724800"))
	want(t, client.Get("/v2/ping"), http.StatusOK, header("Deprecation", ""), header("Sunset", ""))
}

func TestDeprecateWithoutSunset(t *testing.T) {
	client := orbeltest.New(t, func(cfg orbel.Config) (*orbel.App, error) {
		app, err := api(cfg)
		if err != nil {
			return nil, err
		}

		app.Deprecate(1, day(2026, time.December, 20), time.Time{})

		return app, nil
	})

	want(t, client.Get("/v1/users"), http.StatusOK, header("Deprecation", "@1797724800"), header("Sunset", ""))
}

func day(year int, month time.Month, d int) time.Time {
	return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
}

func TestAWrongVersionPanicsWhenDeclared(t *testing.T) {
	noRoutes := func(*orbel.Router, *orbel.App) {}

	for name, declare := range map[string]func(app *orbel.App){
		"version 0":           func(app *orbel.App) { app.Version(0, noRoutes) },
		"version taken":       func(app *orbel.App) { app.Version(1, noRoutes) },
		"unknown deprecation": func(app *orbel.App) { app.Deprecate(3, day(2026, time.December, 20), time.Time{}) },
		"sunset before since": func(app *orbel.App) {
			app.Deprecate(1, day(2026, time.December, 20), day(2026, time.December, 19))
		},
	} {
		t.Run(name, func(t *testing.T) {
			app := built(t, api)

			defer func() {
				if recover() == nil {
					t.Errorf("%s did not panic", name)
				}
			}()

			declare(app)
		})
	}
}
