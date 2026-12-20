package orbel_test

import (
	"net/http"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func withMiddlewares(middlewares ...orbel.Middleware) func() (*orbel.App, error) {
	return func() (*orbel.App, error) {
		app, err := api()

		if err != nil {
			return nil, err
		}

		app.Use(middlewares...)

		return app, nil
	}
}

func TestMiddlewaresWrapTheRoutesInOrder(t *testing.T) {
	tag := func(name string) orbel.Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Add("X-Trace", name)
				next.ServeHTTP(w, r)
			})
		}
	}
	client := orbeltest.New(t, withMiddlewares(tag("first"), tag("second")))

	traced := client.Get("/v1/users").AssertOK()
	if got := traced.Recorder.Header().Values("X-Trace"); len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Errorf("X-Trace = %v, want [first second]", got)
	}

	client.Get("/v1/missing").AssertNotFound().AssertHeader("X-Trace", "first")
	client.Get("/health").AssertOK().AssertHeader("X-Trace", "")
}

func TestCorsAllowsAnyOriginByDefault(t *testing.T) {
	client := orbeltest.New(t, withMiddlewares(orbel.CORS()))

	client.Get("/v1/users", "Origin", "https://app.example.com").AssertOK().
		AssertHeader("Access-Control-Allow-Origin", "*").
		AssertHeader("Access-Control-Expose-Headers", "Location, Deprecation, Sunset, Retry-After, "+
			"RateLimit-Limit, RateLimit-Remaining, RateLimit-Reset, X-Request-Id").
		AssertHeader("Vary", "")
	client.Get("/v1/missing", "Origin", "https://app.example.com").AssertNotFound().
		AssertHeader("Access-Control-Allow-Origin", "*")
	client.Get("/v1/users").AssertOK().AssertHeader("Access-Control-Allow-Origin", "")
}

func TestCorsAnswersPreflightRequests(t *testing.T) {
	client := orbeltest.New(t, withMiddlewares(orbel.CORS("https://app.example.com")))

	client.Request("OPTIONS", "/v1/users", nil, "Origin", "https://app.example.com",
		"Access-Control-Request-Method", "POST", "Access-Control-Request-Headers", "Content-Type").
		AssertNoContent().
		AssertHeader("Access-Control-Allow-Origin", "https://app.example.com").
		AssertHeader("Vary", "Origin").
		AssertHeader("Access-Control-Allow-Methods", "POST").
		AssertHeader("Access-Control-Allow-Headers", "Content-Type").
		AssertHeader("Access-Control-Max-Age", "600").
		AssertHeader("Allow", "")
	client.Request("OPTIONS", "/v1/users", nil, "Origin", "https://evil.example.com",
		"Access-Control-Request-Method", "POST").
		AssertNoContent().
		AssertHeader("Access-Control-Allow-Origin", "").
		AssertHeader("Allow", "GET, HEAD, POST, OPTIONS")
}
