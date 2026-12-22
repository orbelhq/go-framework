package orbel_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
	"github.com/orbelhq/go-framework/problem"
)

// withHeaders answers with headers of its own.
var withHeaders = versioned(func(r *orbel.Router, _ *orbel.App) {
	orbel.Get(r, "/cached", func(*orbel.Request, orbel.None) (any, error) {
		return orbel.Response{Body: orbel.JSON{"id": 1}, Header: http.Header{
			"cache-control": {"max-age=60"}, "Content-Type": {"application/vnd.api+json"}, "Vary": {"Origin"},
			"Content-Security-Policy": {"default-src 'self'"}, "Content-Language": {"fr"}, "ETag": {`"mine"`},
		}}, nil
	})
	orbel.Put(r, "/cached", func(*orbel.Request, orbel.None) (any, error) {
		return orbel.Response{Header: http.Header{"Cache-Control": {"no-transform"}, "Content-Security-Policy": {}}}, nil
	})
	orbel.Get(r, "/seen", func(*orbel.Request, orbel.None) (any, error) {
		seen := &orbel.Response{Body: orbel.JSON{"id": 1}, Header: http.Header{"Cache-Control": {"max-age=60"}}}

		return seen.WithCookie(&http.Cookie{
			Name: "seen", Value: "1", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
		}), nil
	})
	cacheChoosingRoutes(r)
	orbel.Get(r, "/gone", func(*orbel.Request, orbel.None) (any, error) {
		return nil, problem.New(http.StatusGone, "").WithHeader("Cache-Control", "max-age=60")
	})
	orbel.Get(r, "/vanished", func(*orbel.Request, orbel.None) (any, error) {
		vanished := problem.New(http.StatusGone, "")
		vanished.Header = http.Header{
			"cache-control": {"max-age=60"}, "Vary": {"Accept-Language"}, "Content-Security-Policy": {},
		}

		return nil, vanished
	})
	orbel.Get(r, "/binary", func(*orbel.Request, orbel.None) (any, error) {
		return orbel.Response{Body: orbel.JSON{"text": strings.Repeat("a", 2048)},
			Header: http.Header{"Content-Type": {"application/octet-stream"}}}, nil
	})
})

// cachingLine is the Cache-Control that a route sends, and the one of its response to a signed-in request.
type cachingLine struct {
	sent, private []string
}

// cachingLines are the Cache-Control of the routes that set one, by path.
var cachingLines = map[string]cachingLine{
	"/kept":   {[]string{"max-age=60"}, []string{"private", "max-age=60"}},
	"/shared": {[]string{"Public, max-age=60"}, []string{"private", "Public, max-age=60"}},
	"/lines":  {[]string{"no-cache", "no-store"}, []string{"private", "no-cache", "no-store"}},
	"/edge":   {[]string{"max-age=60, S-maxage=600"}, []string{"private", "max-age=60, S-maxage=600"}},
	"/quoted": {
		[]string{`no-cache="a,private,b", private="X-A", max-age=60`},
		[]string{"private", `no-cache="a,private,b", private="X-A", max-age=60`},
	},
	"/late": {
		[]string{"max-age=60", `no-cache="a,private,b"`}, []string{"private", "max-age=60", `no-cache="a,private,b"`},
	},
	"/two": {[]string{"max-age=60", "private"}, []string{"max-age=60", "private"}},
}

// cacheChoosingRoutes choose the Cache-Control of a response that may answer a signed-in request.
func cacheChoosingRoutes(r *orbel.Router) {
	for path, line := range cachingLines {
		caching(r, path, line.sent...)
	}

	orbel.Get(r, "/exposed", func(*orbel.Request, orbel.None) (any, error) {
		return orbel.Response{Body: orbel.JSON{"id": 1}, Header: http.Header{
			"Access-Control-Expose-Headers": {"X-Total-Count"}, "Access-Control-Allow-Origin": {"https://b.example"},
			"set-cookie": {"b=2"}, "Set-Cookie": {"c=3"}, "Link": {`</v1/exposed?page=2>; rel="next"`},
		}}, nil
	})
}

// caching is a route that answers with the lines of Cache-Control.
func caching(r *orbel.Router, path string, lines ...string) {
	orbel.Get(r, path, func(*orbel.Request, orbel.None) (any, error) {
		return orbel.Response{Body: orbel.JSON{"id": 1}, Header: http.Header{"Cache-Control": lines}}, nil
	})
}

// behind is withHeaders behind the middlewares.
func behind(middlewares ...orbel.Middleware) func(cfg orbel.Config) (*orbel.App, error) {
	return func(cfg orbel.Config) (*orbel.App, error) {
		app, err := withHeaders(cfg)
		if err != nil {
			return nil, err
		}

		app.Use(middlewares...)

		return app, nil
	}
}

// settingHeader is a middleware that sets a header of the response.
func settingHeader(name, value string) orbel.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set(name, value)
			next.ServeHTTP(w, r)
		})
	}
}

func TestASignedInResponseStaysPrivate(t *testing.T) {
	client := orbeltest.New(t, withHeaders)

	for path, line := range cachingLines {
		want(t, client.Get("/v1"+path, "Cookie", orbel.SessionCookieName+"=token"), http.StatusOK,
			values("Cache-Control", line.private...))
	}

	want(t, client.Get("/v1/kept", "Authorization", "Bearer token"), http.StatusOK,
		values("Cache-Control", "private", "max-age=60"))
	want(t, client.Get("/v1/kept"), http.StatusOK, values("Cache-Control", "max-age=60"))
	// A problem follows the same rules.
	want(t, client.Get("/v1/gone", "Authorization", "Bearer token"), http.StatusGone,
		values("Cache-Control", "private", "max-age=60"))
	want(t, client.Get("/v1/missing"), http.StatusNotFound, values("Cache-Control", "no-cache"))
}

func TestTheHeadersOfAProblemFollowTheRulesOfAResponse(t *testing.T) {
	client := orbeltest.New(t, behind(orbel.CORS("https://a.example")))

	want(t, client.Get("/v1/vanished", "Origin", "https://a.example", "Authorization", "Bearer token"),
		http.StatusGone, values("Cache-Control", "private", "max-age=60"),
		values("Vary", "Origin", "Accept-Language"),
		values("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'"))
}

// restricting are the Cache-Control of a response behind a middleware that sets one, by its line, path and cookie.
var restricting = []struct {
	line, path, cookie string
	status             int
	want               []string
}{
	{"no-cache, Private", "/v1/kept", "", http.StatusOK, []string{"private", "max-age=60"}},
	{"no-store", "/v1/kept", "", http.StatusOK, []string{"no-store", "max-age=60"}},
	{"no-store", "/v1/kept", orbel.SessionCookieName + "=token", http.StatusOK, []string{"no-store", "max-age=60"}},
	{"private, no-store", "/v1/kept", "", http.StatusOK, []string{"no-store", "private", "max-age=60"}},
	{`private="X-A"`, "/v1/kept", "", http.StatusOK, []string{"max-age=60"}},
	{"no-cache, Private", "/v1/missing", "", http.StatusNotFound, []string{"no-cache, Private"}},
}

func TestTheRestrictionsOfAMiddlewareOnCachesStay(t *testing.T) {
	for _, restricted := range restricting {
		client := orbeltest.New(t, behind(settingHeader("Cache-Control", restricted.line)))
		want(t, client.Get(restricted.path, "Cookie", restricted.cookie), restricted.status,
			values("Cache-Control", restricted.want...))
	}
}

func TestTheHeadersOfAResponseAddToTheListsOfTheMiddlewares(t *testing.T) {
	client := orbeltest.New(t, behind(orbel.CORS("https://a.example"), settingHeader("Set-Cookie", "a=1"),
		settingHeader("Link", `</docs>; rel="deprecation"`)))
	res := client.Get("/v1/exposed", "Origin", "https://a.example")

	want(t, res, http.StatusOK, values("Access-Control-Allow-Origin", "https://b.example"),
		values("Cache-Control", "no-store"),
		values("Link", `</docs>; rel="deprecation"`, `</v1/exposed?page=2>; rel="next"`),
		values("Access-Control-Expose-Headers", "Location, ETag, Deprecation, Sunset, Retry-After, "+
			"RateLimit-Limit, RateLimit-Remaining, RateLimit-Reset, X-Request-Id", "X-Total-Count"))

	// The values of set-cookie and Set-Cookie are those of one header, in the order of no name.
	if cookies := slices.Sorted(slices.Values(res.Header.Values("Set-Cookie"))); !slices.Equal(cookies,
		[]string{"a=1", "b=2", "c=3"}) {
		t.Errorf("Set-Cookie = %q, want a=1 of the middleware, then b=2 and c=3", cookies)
	}

	// A cookie of a middleware keeps the response out of every cache too.
	want(t, client.Get("/v1/kept"), http.StatusOK, values("Cache-Control", "no-store"))
	want(t, client.Get("/v1/missing"), http.StatusNotFound, values("Cache-Control", "no-store"))
}

func TestTheHeadersOfAResponseReplaceThoseOfTheAPI(t *testing.T) {
	client := orbeltest.New(t, withHeaders)
	res := client.Get("/cached", "Accept-Version", "1")

	if res.Header.Get("ETag") == `"mine"` {
		t.Error("the ETag of the response replaced the one of its body")
	}

	want(t, res, http.StatusOK, values("Cache-Control", "max-age=60"), values("Vary", "Accept-Version", "Origin"),
		values("Content-Type", "application/vnd.api+json"), values("Content-Security-Policy", "default-src 'self'"))
	// A 304 carries the headers that the 200 would have, but none that describes the body (RFC 9110 §15.4.5).
	want(t, client.Get("/v1/cached", "If-None-Match", res.Header.Get("ETag")), http.StatusNotModified,
		values("Cache-Control", "max-age=60"), values("Vary", "Origin"), values("ETag", res.Header.Get("ETag")),
		values("Content-Type"), values("Content-Language"))
	// A header without a value keeps the one of the API.
	want(t, client.Put("/v1/cached", nil), http.StatusNoContent, values("Cache-Control", "no-transform"),
		values("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'"))
}

func TestAResponseThatSetsACookieIsNeverStored(t *testing.T) {
	client := orbeltest.New(t, withHeaders)
	res := client.Get("/v1/seen")

	want(t, res, http.StatusOK, values("Cache-Control", "no-store"))
	want(t, client.Get("/v1/seen", "If-None-Match", res.Header.Get("ETag")), http.StatusNotModified,
		values("Cache-Control", "no-store"))
	want(t, client.Get("/v1/seen", "Authorization", "Bearer token"), http.StatusOK, values("Cache-Control", "no-store"))
}

func TestTheContentTypeOfAResponseDecidesItsCompression(t *testing.T) {
	res := orbeltest.New(t, withHeaders).Get("/v1/binary", "Accept-Encoding", "gzip")

	want(t, res, http.StatusOK, values("Content-Encoding"), values("Vary"))
}
