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

// matchesTag tells whether a header of entity tags, If-Match or If-None-Match, names tag or is "*". The comparison
// is strong: a weak W/ tag never matches.
func matchesTag(header, tag string) bool {
	for candidate := range strings.SplitSeq(header, ",") {
		candidate = strings.TrimSpace(candidate)

		if candidate == "*" || candidate == tag {
			return true
		}
	}

	return false
}

// notModified sets the ETag of the body of a GET, and answers 304 without the body when If-None-Match names it.
func notModified(w http.ResponseWriter, r *http.Request, content []byte) bool {
	if !reads(r.Method) {
		return false
	}

	tag := entityTag(content)
	w.Header().Set("ETag", tag)

	if !matchesTag(r.Header.Get("If-None-Match"), tag) {
		return false
	}

	w.WriteHeader(http.StatusNotModified)

	return true
}

// precondition answers 412 when the If-Match of a PUT, PATCH or DELETE does not name the current ETag of the
// resource, read from the GET route of the same path: a client never overwrites a change it has not seen.
func (a *App) precondition(w http.ResponseWriter, r *http.Request, request *Request) error {
	header := r.Header.Get("If-Match")

	if header == "" || reads(r.Method) || r.Method == http.MethodPost {
		return nil
	}

	tag, err := a.currentTag(w, r, request)

	if err != nil || matchesTag(header, tag) {
		return err
	}

	return problem.New(http.StatusPreconditionFailed,
		"The resource changed since its ETag was read: read it again, then send its new ETag in If-Match.")
}

// currentTag is the ETag that GET answers on the path of the request, or the 412 when nothing is there.
func (a *App) currentTag(w http.ResponseWriter, r *http.Request, request *Request) (string, error) {
	changed := problem.New(http.StatusPreconditionFailed, "The resource of If-Match does not exist.")
	route, params, err := a.match(w, http.MethodGet, resolveVersion(r))

	if route == nil || err != nil {
		return "", changed
	}

	get := r.Clone(r.Context())
	get.Method = http.MethodGet

	for name, value := range params {
		get.SetPathValue(name, value)
	}

	result, err := route.handler(&Request{Request: get, page: request.page, session: request.session})

	if notFound := (*data.NotFoundError)(nil); errors.As(err, &notFound) {
		return "", changed
	}

	if err != nil {
		return "", err
	}

	content, err := encodeJSON(body(result))

	return entityTag(content), err
}
