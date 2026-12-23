package orbel_test

import (
	"net/http"
	"testing"

	"github.com/orbelhq/go-framework/v2/orbeltest"
)

func TestAMiddlewareIsBuiltOnce(t *testing.T) {
	builds := 0
	client := orbeltest.New(t, behind(api, func(next http.Handler) http.Handler {
		builds++

		return next
	}))

	client.Get("/v1/users")
	client.Get("/v1/users")

	if builds != 1 {
		t.Errorf("the middleware was built %d times, want 1", builds)
	}
}

// guardedPath is a path that a middleware refuses, as one that protects an area of the API does.
type guardedPath string

func (g guardedPath) refuse(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != string(g) {
			next.ServeHTTP(w, r)

			return
		}

		w.WriteHeader(http.StatusForbidden)
	})
}

func TestAMiddlewareOfTheAppReadsThePathOfTheRoute(t *testing.T) {
	client := orbeltest.New(t, behind(api, guardedPath("/v1/users").refuse))

	want(t, client.Get("/v1/users"), status(http.StatusForbidden))
	want(t, client.Get("/v1/users/"), status(http.StatusForbidden))
	want(t, client.Get("/users", "Accept-Version", "1"), status(http.StatusForbidden))
	want(t, client.Get("/users/", "Accept-Version", "v1"), status(http.StatusForbidden))
	want(t, client.Send(bare(t, http.MethodHead, "/users"), "Accept-Version", "1"), status(http.StatusForbidden))
}

func TestTheResolvedPathLeavesNoEscapedPathBehind(t *testing.T) {
	client := orbeltest.New(t, behind(api, func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Path", r.URL.EscapedPath())
		})
	}))

	want(t, client.Get("/%75sers/3/", "Accept-Version", "1"), status(http.StatusOK), header("X-Path", "/v1/%75sers/3"))
}
