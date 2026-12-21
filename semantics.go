package orbel

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// minGzip is the size from which a body is worth compressing, 1 KB.
const minGzip = 1 << 10

// compressible matches the media types gzip shrinks: JSON, such as application/problem+json, and text.
var compressible = regexp.MustCompile(`(?i)^(application/([a-z0-9.-]+\+)?json|text/)`)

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
	if r.Header.Get("Authorization") != "" || hasCookie(r, SessionCookie) {
		return "private, no-cache"
	}

	return "no-cache"
}

// hasCookie tells whether the request sends the cookie.
func hasCookie(r *http.Request, name string) bool {
	_, err := r.Cookie(name)

	return err == nil
}

// writeBody writes the status and the body, gzipped when gzipFor allows it.
func writeBody(w http.ResponseWriter, r *http.Request, status int, content []byte) {
	if gzipFor(w.Header(), r, len(content)) {
		content = compress(w.Header(), content)
	}

	w.WriteHeader(status)
	_, _ = w.Write(content)
}

// gzipFor tells whether to gzip a body of that size for the client (RFC 9110 §12.5.3): a JSON or text body of
// 1 KB or more, when Accept-Encoding takes gzip. Such a body depends on Accept-Encoding, so Vary names it.
func gzipFor(header http.Header, r *http.Request, size int) bool {
	if size < minGzip || header.Get("Content-Encoding") != "" || !compressible.MatchString(header.Get("Content-Type")) {
		return false
	}

	header.Add("Vary", "Accept-Encoding")

	return acceptsGzip(r.Header.Get("Accept-Encoding"))
}

// acceptsGzip tells whether an Accept-Encoding header gives gzip a weight above zero: by its name, or by "*" when
// gzip is not listed. "br, gzip;q=0.8" takes gzip, "*, gzip;q=0" does not.
func acceptsGzip(header string) bool {
	weights := map[string]float64{}

	for coding := range strings.SplitSeq(strings.ToLower(header), ",") {
		name, params, _ := strings.Cut(coding, ";")
		weight := 1.0

		if q, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			weight, _ = strconv.ParseFloat(q, 64)
		}

		weights[strings.TrimSpace(name)] = weight
	}

	for _, name := range []string{"gzip", "x-gzip", "*"} {
		if weight, ok := weights[name]; ok {
			return weight > 0
		}
	}

	return false
}

// compress is the gzip of the body, and marks the response with Content-Encoding.
func compress(header http.Header, content []byte) []byte {
	var buffer bytes.Buffer

	writer := gzip.NewWriter(&buffer)
	_, _ = writer.Write(content)
	_ = writer.Close()

	header.Set("Content-Encoding", "gzip")

	return buffer.Bytes()
}
