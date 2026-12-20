package orbel

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"

	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/problem"
)

// entityTag is the strong ETag of a response body: the first 128 bits of its SHA-256, so that it changes with
// every change of the JSON.
func entityTag(content []byte) string {
	sum := sha256.Sum256(content)

	return `"` + base64.RawURLEncoding.EncodeToString(sum[:16]) + `"`
}

// gzipTag is the ETag of the gzip representation of a body: "abc" becomes "abc-gzip". It is another
// representation of the same state, so both tags match it.
func gzipTag(tag string) string {
	return strings.TrimSuffix(tag, `"`) + `-gzip"`
}

// matchesTag tells whether an If-Match header names tag, or its gzip tag, or is "*". The comparison is strong
// (RFC 9110 §8.8.3.2): a weak W/ tag never matches.
func matchesTag(header, tag string) bool {
	for candidate := range strings.SplitSeq(header, ",") {
		candidate = strings.TrimSpace(candidate)

		if candidate == "*" || candidate == tag || candidate == gzipTag(tag) {
			return true
		}
	}

	return false
}

// notModified sets the ETag of the body of a GET, the gzip one when the body is gzipped, and answers 304 without
// the body when If-None-Match names it. If-None-Match compares weakly (RFC 9110 §13.1.2): W/ is ignored.
func notModified(w http.ResponseWriter, r *http.Request, tag string, gzip bool) bool {
	if !reads(r.Method) {
		return false
	}

	w.Header().Set("ETag", tag)

	if gzip {
		w.Header().Set("ETag", gzipTag(tag))
	}

	weak := strings.ReplaceAll(r.Header.Get("If-None-Match"), "W/", "")

	if !matchesTag(weak, tag) {
		return false
	}

	w.Header().Del("Content-Type")
	w.WriteHeader(http.StatusNotModified)

	return true
}

// precondition answers 412 when the If-Match of a PUT, PATCH or DELETE does not name the current ETag of the
// resource, read from the GET route of the same path, so that a client never overwrites a change it has not seen;
// or when its If-None-Match names it, such as * on a resource that exists (RFC 9110 §13.1.2).
func (a *App) precondition(w http.ResponseWriter, r *http.Request) error {
	ifMatch, ifNoneMatch := r.Header.Get("If-Match"), r.Header.Get("If-None-Match")

	if ifMatch+ifNoneMatch == "" || reads(r.Method) || r.Method == http.MethodPost {
		return nil
	}

	tag, err := a.currentTag(w, r)

	if err != nil {
		return err
	}

	return failedPrecondition(ifMatch, ifNoneMatch, tag)
}

// failedPrecondition is the 412 of a write whose If-Match does not name tag, or whose If-None-Match does; tag is
// "" when the path has no resource.
func failedPrecondition(ifMatch, ifNoneMatch, tag string) error {
	switch {
	case ifMatch != "" && tag == "":
		return problem.New(http.StatusPreconditionFailed, "The resource of If-Match does not exist.")
	case ifMatch != "" && !matchesTag(ifMatch, tag):
		return problem.New(http.StatusPreconditionFailed,
			"The resource changed since its ETag was read: read it again, then send its new ETag in If-Match.")
	case ifNoneMatch != "" && tag != "" && matchesTag(strings.ReplaceAll(ifNoneMatch, "W/", ""), tag):
		return problem.New(http.StatusPreconditionFailed,
			"If-None-Match matches the current resource: it was not changed.")
	}

	return nil
}

// currentTag is the ETag that GET answers on the path of the request, or "" when nothing is there.
func (a *App) currentTag(w http.ResponseWriter, r *http.Request) (string, error) {
	route, params, err := a.match(w, http.MethodGet, resolveVersion(r))

	if route == nil || err != nil {
		return "", nil
	}

	get := r.Clone(r.Context())
	get.Method = http.MethodGet

	for name, value := range params {
		get.SetPathValue(name, value)
	}

	result, err := a.read(get, route)

	if notFound := (*data.NotFoundError)(nil); errors.As(err, &notFound) {
		return "", nil
	}

	if err != nil {
		return "", err
	}

	content, err := encodeJSON(body(result))

	return entityTag(content), err
}

// read runs the GET route as a GET request would: with its session and its input, so that If-Match never shows
// what the GET route keeps from the client.
func (a *App) read(get *http.Request, route *Route) (any, error) {
	session, err := a.authenticate(get, route)

	if err != nil {
		return nil, err
	}

	request, err := a.request(get, route)

	if err != nil {
		return nil, err
	}

	request.session = session

	return route.handler(request)
}
