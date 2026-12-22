package orbel_test

import (
	"net/http"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

// counted is a middleware that counts how many times it is built.
func counted(builds *int) orbel.Middleware {
	return func(next http.Handler) http.Handler {
		*builds++

		return next
	}
}

func TestAMiddlewareOfTheAppIsBuiltOnceWhateverTheCallsOfUse(t *testing.T) {
	builds := 0
	client := orbeltest.New(t, withMiddlewares(counted(&builds)))
	client.App().Use(counted(new(int)))

	client.Get("/v1/users")
	client.Get("/v1/users")

	if builds != 1 {
		t.Errorf("the first middleware was built %d times, want 1", builds)
	}
}

func TestUseAfterTheFirstRequestPanics(t *testing.T) {
	client := orbeltest.New(t, api)
	client.Get("/v1/users")

	defer func() {
		if recover() == nil {
			t.Error("app.Use after the first request did not panic")
		}
	}()

	client.App().Use(counted(new(int)))
}

// forbidden is a middleware that refuses every request.
func forbidden(http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})
}

// failsOnce is a middleware that panics the first time it is built.
func failsOnce() orbel.Middleware {
	failed := false

	return func(next http.Handler) http.Handler {
		if !failed {
			failed = true

			panic("the middleware cannot be built")
		}

		return next
	}
}

// guardedRoute is the API of a route behind forbidden then a middleware that fails once, on the route.
func guardedRoute(cfg orbel.Config) (*orbel.App, error) {
	return versioned(func(r *orbel.Router, _ *orbel.App) {
		orbel.Get(r, "/secret", func(*orbel.Request, orbel.None) (string, error) { return "secret", nil }).
			Use(forbidden, failsOnce())
	})(cfg)
}

func TestAMiddlewareThatFailsToBeBuiltIsNeverSkipped(t *testing.T) {
	for _, guarded := range []guardedPath{
		{name: "app.Use", build: withMiddlewares(forbidden, failsOnce()), path: "/v1/users"},
		{name: "Route.Use", build: guardedRoute, path: "/v1/secret"},
	} {
		t.Run(guarded.name, guarded.alwaysFails)
	}
}

// guardedPath is an API whose path is behind forbidden then a middleware that fails once.
type guardedPath struct {
	name  string
	build func(cfg orbel.Config) (*orbel.App, error)
	path  string
}

// alwaysFails checks that each request to the guarded path answers 500, the first one and the next ones.
func (g guardedPath) alwaysFails(t *testing.T) {
	client := orbeltest.New(t, g.build)

	for range 3 {
		want(t, client.Get(g.path), http.StatusInternalServerError)
	}
}

func TestUseAfterAChainThatFailedToBeBuiltPanics(t *testing.T) {
	client := orbeltest.New(t, withMiddlewares(failsOnce()))
	want(t, client.Get("/v1/users"), http.StatusInternalServerError)

	panics(t, func() { client.App().Use(counted(new(int))) })
}

// guards is a middleware that refuses the path, as one that protects an area of the API does.
func guards(path string) orbel.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == path {
				w.WriteHeader(http.StatusForbidden)

				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func TestAMiddlewareOfTheAppReadsThePathOfTheRoute(t *testing.T) {
	client := orbeltest.New(t, withMiddlewares(guards("/v1/users")))

	want(t, client.Get("/v1/users"), http.StatusForbidden)
	want(t, client.Get("/v1/users/"), http.StatusForbidden)
	want(t, client.Get("/users", "Accept-Version", "1"), http.StatusForbidden)
	want(t, client.Get("/users/", "Accept-Version", "v1"), http.StatusForbidden)
	want(t, client.Request(http.MethodHead, "/users", nil, "Accept-Version", "1"), http.StatusForbidden)
}

func TestTheResolvedPathLeavesNoEscapedPathBehind(t *testing.T) {
	client := orbeltest.New(t, withMiddlewares(func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Path", r.URL.EscapedPath())
			w.Header().Set("X-Raw-Path", r.URL.RawPath)
		})
	}))

	want(t, client.Get("/users%2F3/", "Accept-Version", "1"), http.StatusOK, header("X-Path", "/v1/users/3"),
		header("X-Raw-Path", ""))
}
