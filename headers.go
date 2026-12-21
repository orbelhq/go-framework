package orbel

import (
	"net/http"
)

// setDefaultHeaders sets the headers every response starts with; a middleware or a handler that sets one of them
// replaces it. Cache-Control follows RFC 9111: a client may keep a response but checks its ETag before it uses it,
// and a shared cache never keeps the response to a signed-in request. Vary names Accept-Version on a path that has
// no /v{n} prefix, as that header chooses the version.
func setDefaultHeaders(header http.Header, r *http.Request) {
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Cache-Control", cacheControl(r))

	if !versionPrefix.MatchString(r.URL.Path) {
		header.Add("Vary", "Accept-Version")
	}
}

func cacheControl(r *http.Request) string {
	if r.Header.Get("Authorization") != "" || hasCookie(r, SessionCookieName) {
		return "private, no-cache"
	}

	return "no-cache"
}

// hasCookie tells whether the request sends the cookie.
func hasCookie(r *http.Request, name string) bool {
	_, err := r.Cookie(name)

	return err == nil
}
