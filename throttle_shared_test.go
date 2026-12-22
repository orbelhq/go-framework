package orbel_test

import (
	"net/http"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

// loginRoutes are the routes of a domain that each version declares, with the login throttle on one route.
func loginRoutes(r *orbel.Router, app *orbel.App) {
	orbel.Post(r, "/login", noContent).Use(app.Throttle("login", 2, time.Minute))
}

// noContent answers 204.
func noContent(*orbel.Request, orbel.None) (orbel.None, error) {
	return orbel.None{}, nil
}

// twoVersions is the API of the login routes in v1 and v2.
func twoVersions(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	app.Version(1, loginRoutes)
	app.Version(2, loginRoutes)

	return app, nil
}

func TestAThrottleThatTwoVersionsDeclareCountsOneTotal(t *testing.T) {
	client := orbeltest.New(t, twoVersions)

	want(t, client.Post("/v1/login", nil), http.StatusNoContent, header("RateLimit-Remaining", "1"))
	want(t, client.Post("/v2/login", nil), http.StatusNoContent, header("RateLimit-Remaining", "0"))
	want(t, client.Post("/v1/login", nil), http.StatusTooManyRequests)
}

func TestAThrottleThatTwoVersionsDeclareCountsOnTheCounterOfTheApp(t *testing.T) {
	shared := &counter{}
	client := orbeltest.New(t, func(cfg orbel.Config) (*orbel.App, error) {
		cfg.RateCounter = shared

		return twoVersions(cfg)
	})

	client.Post("/v1/login", nil)
	client.Post("/v2/login", nil)

	if len(shared.keys) != 2 || shared.keys[0] != shared.keys[1] {
		t.Errorf("keys of a request of each version = %v, want the same key twice", shared.keys)
	}
}

// guardedTwice is the API of the login route behind the login throttle, under a version and a group behind it too.
func guardedTwice(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, app *orbel.App) {
		r.Use(app.Throttle("login", 2, time.Minute))
		r.Group("/admin", func(group *orbel.Router) {
			group.Use(app.Throttle("login", 2, time.Minute))
			loginRoutes(group, app)
		})
	})

	return app, nil
}

func TestARequestThroughTheSameThrottleThreeTimesIsCountedOnce(t *testing.T) {
	want(t, orbeltest.New(t, guardedTwice).Post("/v1/admin/login", nil), http.StatusNoContent,
		header("RateLimit-Remaining", "1"))
}

func TestAThrottleDeclaredAgainWithOtherLimitsPanicsWithBoth(t *testing.T) {
	app := built(t, twoVersions)

	defer func() {
		if got := recover(); got != `orbel: the throttle "login" is declared twice with other limits: `+
			`2 per 1m0s, then 3 per 1m0s` {
			t.Errorf("recover() = %v, want the two limits", got)
		}
	}()

	app.Throttle("login", 3, time.Minute)
}
