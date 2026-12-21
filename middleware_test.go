package orbel_test

import (
	"net/http"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func withMiddlewares(middlewares ...orbel.Middleware) func(cfg orbel.Config) (*orbel.App, error) {
	return func(cfg orbel.Config) (*orbel.App, error) {
		app, err := api(cfg)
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

	traced := client.Get("/v1/users")
	want(t, traced, http.StatusOK)
	if got := traced.Header.Values("X-Trace"); len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Errorf("X-Trace = %v, want [first second]", got)
	}

	want(t, client.Get("/v1/missing"), http.StatusNotFound, header("X-Trace", "first"))
	want(t, client.Get("/health"), http.StatusOK, header("X-Trace", ""))
}

func TestCorsAllowsAnyOriginByDefault(t *testing.T) {
	client := orbeltest.New(t, withMiddlewares(orbel.CORS()))

	want(
		t,
		client.Get("/v1/users", "Origin", "https://app.example.com"),
		http.StatusOK,
		header("Access-Control-Allow-Origin", "*"),
		header("Access-Control-Expose-Headers", "Location, ETag, Deprecation, Sunset, Retry-After, "+
			"RateLimit-Limit, RateLimit-Remaining, RateLimit-Reset, X-Request-Id"),
		header("Vary", ""),
	)
	want(
		t,
		client.Get("/v1/missing", "Origin", "https://app.example.com"),
		http.StatusNotFound,
		header("Access-Control-Allow-Origin", "*"),
	)
	want(t, client.Get("/v1/users"), http.StatusOK, header("Access-Control-Allow-Origin", ""))
}

func TestCorsAnswersPreflightRequests(t *testing.T) {
	client := orbeltest.New(t, withMiddlewares(orbel.CORS("https://app.example.com")))

	allowed := client.Request(http.MethodOptions, "/v1/users", nil, "Origin", "https://app.example.com",
		"Access-Control-Request-Method", "POST", "Access-Control-Request-Headers", "Content-Type")
	want(t, allowed, http.StatusNoContent,
		header("Access-Control-Allow-Origin", "https://app.example.com"), header("Vary", "Origin"),
		header("Access-Control-Allow-Methods", "POST"), header("Access-Control-Allow-Headers", "Content-Type"),
		header("Access-Control-Max-Age", "600"), header("Allow", ""))

	want(t, preflight(client, "https://evil.example.com"), http.StatusNoContent,
		header("Access-Control-Allow-Origin", ""), header("Allow", "GET, HEAD, POST, OPTIONS"), header("Vary", "Origin"))
	want(t, client.Get("/v1/users"), http.StatusOK, header("Access-Control-Allow-Origin", ""), header("Vary", "Origin"))
}

// preflight asks whether the origin may send a POST to /v1/users.
func preflight(client *orbeltest.Client, origin string) *orbeltest.Response {
	return client.Request(http.MethodOptions, "/v1/users", nil, "Origin", origin, "Access-Control-Request-Method", "POST")
}

func TestCORSWithCredentialsLetsTheListedOriginsSendTheCookie(t *testing.T) {
	client := orbeltest.New(
		t,
		withMiddlewares(orbel.CORSWithCredentials("https://app.example.com", "https://admin.example.com")),
	)

	want(t, client.Get("/v1/users", "Origin", "https://admin.example.com"), http.StatusOK,
		header("Access-Control-Allow-Origin", "https://admin.example.com"),
		header("Access-Control-Allow-Credentials", "true"))
	want(t, preflight(client, "https://app.example.com"), http.StatusNoContent,
		header("Access-Control-Allow-Credentials", "true"))
	want(t, client.Get("/v1/users", "Origin", "https://evil.example.com"), http.StatusOK,
		header("Access-Control-Allow-Origin", ""), header("Access-Control-Allow-Credentials", ""))
}

func TestCORSLetsNoOriginSendTheCookie(t *testing.T) {
	client := orbeltest.New(t, withMiddlewares(orbel.CORS("https://app.example.com")))

	want(t, client.Get("/v1/users", "Origin", "https://app.example.com"), http.StatusOK,
		header("Access-Control-Allow-Credentials", ""))
}

func TestCORSWithCredentialsNeverTakesAnyOrigin(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error(`CORSWithCredentials("*") did not panic`)
		}
	}()

	orbel.CORSWithCredentials("https://app.example.com", "*")
}

func TestAPreflightVariesByTheHeadersItEchoes(t *testing.T) {
	client := orbeltest.New(t, withMiddlewares(orbel.CORS()))
	res := client.Request(http.MethodOptions, "/v1/users", nil, "Origin", "https://app.example.com",
		"Access-Control-Request-Method", "POST")

	vary := strings.Join(res.Header.Values("Vary"), ", ")
	if !strings.Contains(vary, "Access-Control-Request-Method, Access-Control-Request-Headers") ||
		strings.Contains(vary, "Origin") {
		t.Errorf("Vary = %q", vary)
	}
}
