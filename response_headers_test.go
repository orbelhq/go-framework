package orbel_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/orbeltest"
	"github.com/orbelhq/go-framework/v2/problem"
)

// one is the body of the routes that choose their headers.
var one = orbel.JSON{"id": 1}

// headed is a handler that answers one with headers of its own.
func headed(header http.Header) orbel.HandlerFunc[orbel.None, orbel.Response[orbel.JSON]] {
	return answering(orbel.Response[orbel.JSON]{Body: one, Header: header})
}

// vanished is a problem with headers of its own.
func vanished() *problem.Error {
	gone := problem.New(http.StatusGone, "")
	gone.Header = http.Header{
		"cache-control": {"max-age=60"}, "Vary": {"Accept-Language"}, "Content-Security-Policy": {},
	}

	return gone
}

// exposed are headers that list values, beside one that does not.
var exposed = http.Header{
	"Access-Control-Expose-Headers": {"X-Total-Count"}, "Access-Control-Allow-Origin": {"https://b.example"},
	"set-cookie": {"b=2"}, "Set-Cookie": {"c=3"}, "Link": {`</v1/exposed?page=2>; rel="next"`},
}

// withHeaders answers with headers of its own.
func withHeaders(app *orbel.App) {
	app.Version(1, orbel.Routes{
		orbel.Get("/cached", headed(http.Header{
			"cache-control": {"max-age=60"}, "Content-Type": {"application/vnd.api+json"}, "Vary": {"Origin"},
			"Content-Security-Policy": {"default-src 'self'"}, "Content-Language": {"fr"}, "ETag": {`"mine"`},
		})),
		orbel.Put("/cached", answering(orbel.Response[orbel.None]{Header: http.Header{
			"Cache-Control": {"no-transform"}, "Content-Security-Policy": {},
		}})),
		orbel.Get("/seen", answering(orbel.Response[orbel.JSON]{
			Body: one, Header: http.Header{"Cache-Control": {"max-age=60"}},
		}.WithCookie(cookieOf("seen")))),
		orbel.Get("/gone", failing(problem.New(http.StatusGone, "").WithHeader("Cache-Control", "max-age=60"))),
		orbel.Get("/vanished", failing(vanished())),
		orbel.Get("/binary", answering(orbel.Response[string]{
			Body: strings.Repeat("a", 2048), Header: http.Header{"Content-Type": {"application/octet-stream"}},
		})),
		orbel.Get("/exposed", headed(exposed)),
	}, cachingRoutes())
}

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

// cachingRoutes answer with the lines of cachingLines.
func cachingRoutes() orbel.Routes {
	var routes orbel.Routes

	for path, line := range cachingLines {
		routes = append(routes, orbel.Get(path, headed(http.Header{"Cache-Control": line.sent})))
	}

	return routes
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
		want(t, client.Get("/v1"+path, "Cookie", orbel.SessionCookieName+"=token"), status(http.StatusOK),
			values("Cache-Control", line.private...))
	}

	want(t, client.Get("/v1/kept", "Authorization", "Bearer token"), status(http.StatusOK),
		values("Cache-Control", "private", "max-age=60"))
	want(t, client.Get("/v1/kept"), status(http.StatusOK), values("Cache-Control", "max-age=60"))
	// A problem follows the same rules.
	want(t, client.Get("/v1/gone", "Authorization", "Bearer token"), status(http.StatusGone),
		values("Cache-Control", "private", "max-age=60"))
	want(t, client.Get("/v1/missing"), status(http.StatusNotFound), values("Cache-Control", "no-cache"))
}

func TestTheHeadersOfAProblemFollowTheRulesOfAResponse(t *testing.T) {
	client := orbeltest.New(t, behind(withHeaders, orbel.CORS("https://a.example")))

	want(t, client.Get("/v1/vanished", "Origin", "https://a.example", "Authorization", "Bearer token"),
		status(http.StatusGone), values("Cache-Control", "private", "max-age=60"),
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
		client := orbeltest.New(t, behind(withHeaders, settingHeader("Cache-Control", restricted.line)))
		want(t, client.Get(restricted.path, "Cookie", restricted.cookie), status(restricted.status),
			values("Cache-Control", restricted.want...))
	}
}

func TestTheHeadersOfAResponseAddToTheListsOfTheMiddlewares(t *testing.T) {
	client := orbeltest.New(t, behind(withHeaders, orbel.CORS("https://a.example"), settingHeader("Set-Cookie", "a=1"),
		settingHeader("Link", `</docs>; rel="deprecation"`)))
	res := client.Get("/v1/exposed", "Origin", "https://a.example")

	want(t, res, status(http.StatusOK), values("Access-Control-Allow-Origin", "https://b.example"),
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
	want(t, client.Get("/v1/kept"), status(http.StatusOK), values("Cache-Control", "no-store"))
	want(t, client.Get("/v1/missing"), status(http.StatusNotFound), values("Cache-Control", "no-store"))
}

func TestTheHeadersOfAResponseReplaceThoseOfTheAPI(t *testing.T) {
	client := orbeltest.New(t, withHeaders)
	res := client.Get("/cached", "Accept-Version", "1")

	if res.Header.Get("ETag") == `"mine"` {
		t.Error("the ETag of the response replaced the one of its body")
	}

	want(t, res, status(http.StatusOK), values("Cache-Control", "max-age=60"), values("Vary", "Accept-Version", "Origin"),
		values("Content-Type", "application/vnd.api+json"), values("Content-Security-Policy", "default-src 'self'"))
	// A 304 carries the headers that the 200 would have, but none that describes the body (RFC 9110 §15.4.5).
	want(t, client.Get("/v1/cached", "If-None-Match", res.Header.Get("ETag")), status(http.StatusNotModified),
		values("Cache-Control", "max-age=60"), values("Vary", "Origin"), values("ETag", res.Header.Get("ETag")),
		values("Content-Type"), values("Content-Language"))
	// A header without a value keeps the one of the API.
	want(t, client.Put("/v1/cached", nil), status(http.StatusNoContent), values("Cache-Control", "no-transform"),
		values("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'"))
}

func TestAResponseThatSetsACookieIsNeverStored(t *testing.T) {
	client := orbeltest.New(t, withHeaders)
	res := client.Get("/v1/seen")

	want(t, res, status(http.StatusOK), values("Cache-Control", "no-store"))
	want(t, client.Get("/v1/seen", "If-None-Match", res.Header.Get("ETag")), status(http.StatusNotModified),
		values("Cache-Control", "no-store"))
	want(t, client.Get("/v1/seen", "Authorization", "Bearer token"), status(http.StatusOK),
		values("Cache-Control", "no-store"))
}

func TestTheContentTypeOfAResponseDecidesItsCompression(t *testing.T) {
	res := orbeltest.New(t, withHeaders).Get("/v1/binary", "Accept-Encoding", "gzip")

	want(t, res, status(http.StatusOK), values("Content-Encoding"), values("Vary"))
}
