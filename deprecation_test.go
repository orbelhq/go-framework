package orbel_test

import (
	"net/http"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func TestADeprecatedVersionAnnouncesItsSunset(t *testing.T) {
	client := orbeltest.New(t, func() (*orbel.App, error) {
		app, err := api()

		if err != nil {
			return nil, err
		}

		app.Version(2, func(r *orbel.Router, _ *orbel.App) {
			r.Get("/ping", func(*orbel.Request) (any, error) { return orbel.JSON{"pong": true}, nil })
		})
		app.Deprecate(1, "2026-12-20", "2027-07-01")

		return app, nil
	})

	want(t, client.Get("/v1/users"), http.StatusOK, header("Deprecation", "@1797724800"), header("Sunset", "Thu, 01 Jul 2027 00:00:00 GMT"))
	want(t, client.Get("/v1/users/99"), http.StatusNotFound, header("Deprecation", "@1797724800"))
	want(t, client.Get("/v2/ping"), http.StatusOK, header("Deprecation", ""), header("Sunset", ""))
}

func TestDeprecateWithoutSunset(t *testing.T) {
	client := orbeltest.New(t, func() (*orbel.App, error) {
		app, err := api()

		if err != nil {
			return nil, err
		}

		app.Deprecate(1, "2026-12-20", "")

		return app, nil
	})

	want(t, client.Get("/v1/users"), http.StatusOK, header("Deprecation", "@1797724800"), header("Sunset", ""))
}

func TestDeprecateRefusesAWrongDate(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Deprecate accepted 20/12/2026")
		}
	}()

	built(t, api).Deprecate(1, "20/12/2026", "")
}
