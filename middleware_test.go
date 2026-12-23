package orbel_test

import (
	"net/http"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/orbeltest"
)

func TestMiddlewaresWrapTheRoutesInOrder(t *testing.T) {
	client := orbeltest.New(t, behind(api, trace("first"), trace("second")))
	users := client.Get("/v1/users")

	want(t, users, status(http.StatusOK))
	traced(t, users, "first", "second")
	want(t, client.Get("/v1/missing"), status(http.StatusNotFound), header("X-Trace", "first"))
	want(t, client.Get("/health"), status(http.StatusOK), header("X-Trace", ""))
}

func TestCorsAllowsAnyOriginWithAStar(t *testing.T) {
	client := orbeltest.New(t, behind(api, orbel.CORS("*")))

	want(
		t,
		client.Get("/v1/users", "Origin", "https://app.example.com"),
		status(http.StatusOK),
		header("Access-Control-Allow-Origin", "*"),
		header("Access-Control-Expose-Headers", "Location, ETag, Link, Deprecation, Sunset, Retry-After, "+
			"RateLimit, RateLimit-Policy, X-Request-Id, Idempotent-Replayed"),
		header("Vary", "Accept-Encoding"),
	)
	want(
		t,
		client.Get("/v1/missing", "Origin", "https://app.example.com"),
		status(http.StatusNotFound),
		header("Access-Control-Allow-Origin", "*"),
	)
	want(t, client.Get("/v1/users"), status(http.StatusOK), header("Access-Control-Allow-Origin", ""))
}

func TestCorsAnswersPreflightRequests(t *testing.T) {
	client := orbeltest.New(t, behind(api, orbel.CORS("https://app.example.com")))

	allowed := client.Send(bare(t, http.MethodOptions, "/v1/users"), "Origin", "https://app.example.com",
		"Access-Control-Request-Method", "POST", "Access-Control-Request-Headers", "Content-Type")
	want(t, allowed, status(http.StatusNoContent),
		header("Access-Control-Allow-Origin", "https://app.example.com"), header("Vary", "Origin"),
		header("Access-Control-Allow-Methods", "POST"), header("Access-Control-Allow-Headers", "Content-Type"),
		header("Access-Control-Max-Age", "600"), header("Allow", ""))

	want(t, preflight(t, client, "https://evil.example.com"), status(http.StatusNoContent),
		header("Access-Control-Allow-Origin", ""), header("Allow", "GET, HEAD, POST, OPTIONS"), header("Vary", "Origin"))
	want(t, client.Get("/v1/users"), status(http.StatusOK), header("Access-Control-Allow-Origin", ""),
		header("Vary", "Origin"))
}

// preflight asks whether the origin may send a POST to /v1/users.
func preflight(t *testing.T, client *orbeltest.Client, origin string) *orbeltest.Response {
	t.Helper()

	return client.Send(bare(t, http.MethodOptions, "/v1/users"), "Origin", origin, "Access-Control-Request-Method", "POST")
}

func TestCORSWithCredentialsLetsTheListedOriginsSendTheCookie(t *testing.T) {
	client := orbeltest.New(
		t,
		behind(api, orbel.CORSWithCredentials("https://app.example.com", "https://admin.example.com")),
	)

	want(t, client.Get("/v1/users", "Origin", "https://admin.example.com"), status(http.StatusOK),
		header("Access-Control-Allow-Origin", "https://admin.example.com"),
		header("Access-Control-Allow-Credentials", "true"))
	want(t, preflight(t, client, "https://app.example.com"), status(http.StatusNoContent),
		header("Access-Control-Allow-Credentials", "true"))
	want(t, client.Get("/v1/users", "Origin", "https://evil.example.com"), status(http.StatusOK),
		header("Access-Control-Allow-Origin", ""), header("Access-Control-Allow-Credentials", ""))
}

func TestCORSLetsNoOriginSendTheCookie(t *testing.T) {
	client := orbeltest.New(t, behind(api, orbel.CORS("https://app.example.com")))

	want(t, client.Get("/v1/users", "Origin", "https://app.example.com"), status(http.StatusOK),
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
	client := orbeltest.New(t, behind(api, orbel.CORS("*")))
	res := client.Send(bare(t, http.MethodOptions, "/v1/users"), "Origin", "https://app.example.com",
		"Access-Control-Request-Method", "POST")

	vary := strings.Join(res.Header.Values("Vary"), ", ")
	if !strings.Contains(vary, "Access-Control-Request-Method, Access-Control-Request-Headers") ||
		strings.Contains(vary, "Origin") {
		t.Errorf("Vary = %q", vary)
	}
}

func TestACrossOriginGetIsNotAPreflight(t *testing.T) {
	client := orbeltest.New(t, behind(api, orbel.CORS("https://shop.example")))

	want(t, client.Get("/v1/users", "Origin", "https://shop.example", "Access-Control-Request-Method", "GET"),
		status(http.StatusOK), body("data", []any{}))
}
