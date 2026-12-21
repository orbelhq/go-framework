package orbel

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"iter"
	"net/http"
	"strings"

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

// entityTags reads the list of an If-Match or If-None-Match header (RFC 9110 §8.8.3): each tag with its quotes, and
// whether it is weak (W/). A comma inside the quotes of a tag is part of it; "*" is a tag of its own.
func entityTags(header string) iter.Seq2[string, bool] {
	return func(yield func(string, bool) bool) {
		for rest := header; rest != ""; {
			rest = strings.TrimLeft(rest, " \t,")
			weak := strings.HasPrefix(rest, "W/")
			rest = strings.TrimPrefix(rest, "W/")

			var tag string

			tag, rest = nextTag(rest)

			if tag != "" && !yield(tag, weak) {
				return
			}
		}
	}
}

// nextTag cuts the first tag of a list: "*", or a quoted tag; the text up to the next comma is no tag.
func nextTag(list string) (tag, rest string) {
	if after, ok := strings.CutPrefix(list, "*"); ok {
		return "*", after
	}

	if strings.HasPrefix(list, `"`) {
		if end := strings.IndexByte(list[1:], '"'); end >= 0 {
			return list[:end+2], list[end+2:]
		}
	}

	_, rest, _ = strings.Cut(list, ",")

	return "", rest
}

// matchesTag tells whether an If-Match or If-None-Match header names tag, or its gzip tag, or is "*". A strong
// comparison (If-Match, RFC 9110 §8.8.3.2) never matches a weak W/ tag; a weak one (If-None-Match) ignores W/.
func matchesTag(header, tag string, strong bool) bool {
	for candidate, weak := range entityTags(header) {
		if (!strong || !weak) && (candidate == "*" || candidate == tag || candidate == gzipTag(tag)) {
			return true
		}
	}

	return false
}

// notModified sets the ETag of the body of a GET, the gzip one when the body is gzipped, and answers 304 without
// the body when If-None-Match names it. If-None-Match compares weakly (RFC 9110 §13.1.2): W/ is ignored.
func notModified(w http.ResponseWriter, r *http.Request, tag string, gzipped bool) bool {
	if !isReadMethod(r.Method) {
		return false
	}

	w.Header().Set("ETag", tag)

	if gzipped {
		w.Header().Set("ETag", gzipTag(tag))
	}

	if !matchesTag(r.Header.Get("If-None-Match"), tag, false) {
		return false
	}

	w.Header().Del("Content-Type")
	w.WriteHeader(http.StatusNotModified)

	return true
}

// CheckPrecondition answers 412 when the If-Match of the request does not name the ETag of current, the resource
// as a GET of the same path answers it, or when its If-None-Match does, such as * on a resource that exists
// (RFC 9110 §13.1). A PUT, PATCH or DELETE handler calls it with the resource it just read, before it changes it,
// so that a client never overwrites a change it has not seen:
//
//	user, err := h.users.Get(r.Context(), r.ID())
//	if err != nil {
//		return nil, err
//	}
//
//	if err := r.CheckPrecondition(NewResponse(user)); err != nil {
//		return nil, err
//	}
//
// A route whose handler does not call it ignores If-Match and If-None-Match. A nil current is a resource that does
// not exist.
func (r *Request) CheckPrecondition(current any) error {
	ifMatch, ifNoneMatch := r.Header.Get("If-Match"), r.Header.Get("If-None-Match")

	if ifMatch+ifNoneMatch == "" {
		return nil
	}

	tag := ""

	if current != nil {
		content, err := json.Marshal(envelope(current))
		if err != nil {
			return fmt.Errorf("orbel: the resource cannot be JSON: %w", err)
		}

		tag = entityTag(content)
	}

	return failedPrecondition(ifMatch, ifNoneMatch, tag)
}

// failedPrecondition is the 412 of a write whose If-Match does not name tag, or whose If-None-Match does; tag is
// "" when the path has no resource.
func failedPrecondition(ifMatch, ifNoneMatch, tag string) error {
	switch {
	case ifMatch != "" && (tag == "" || !matchesTag(ifMatch, tag, true)):
		// One message whether the resource changed or does not exist: a 412 never tells which ids exist.
		return problem.New(http.StatusPreconditionFailed,
			"If-Match does not name the current version of the resource: read it again, then send its ETag.")
	case ifNoneMatch != "" && tag != "" && matchesTag(ifNoneMatch, tag, false):
		return problem.New(http.StatusPreconditionFailed,
			"If-None-Match matches the current resource: it was not changed.")
	}

	return nil
}
