package orbel

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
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

// listedTag is one tag of an If-Match or If-None-Match header, with its quotes, and whether it is weak (W/).
type listedTag struct {
	value string
	weak  bool
}

// entityTags reads the list of an If-Match or If-None-Match header (RFC 9110 §8.8.3). A comma inside the quotes of
// a tag is part of it; "*" is a tag of its own; text that is no tag is skipped.
func entityTags(header string) []listedTag {
	var tags []listedTag

	for rest := header; rest != ""; {
		var tag listedTag

		tag, rest = nextListed(rest)
		tags = append(tags, tag)
	}

	return slices.DeleteFunc(tags, func(tag listedTag) bool { return tag.value == "" })
}

// nextListed cuts the first entry of a list: its tag, empty when it is no tag, and whether it is weak.
func nextListed(list string) (listedTag, string) {
	rest := strings.TrimLeft(list, " \t,")
	weak := strings.HasPrefix(rest, "W/")
	value, rest := nextTag(strings.TrimPrefix(rest, "W/"))

	return listedTag{value: value, weak: weak}, rest
}

// nextTag cuts the first tag of a list: "*", or a quoted tag; the text up to the next comma is no tag.
func nextTag(list string) (tag, rest string) {
	if after, ok := strings.CutPrefix(list, "*"); ok {
		return "*", after
	}

	if end := quotedEnd(list); end > 0 {
		return list[:end], list[end:]
	}

	_, rest, _ = strings.Cut(list, ",")

	return "", rest
}

// quotedEnd is the length of the quoted tag that starts the list, 0 when it starts with none.
func quotedEnd(list string) int {
	if !strings.HasPrefix(list, `"`) {
		return 0
	}

	closing := strings.IndexByte(list[1:], '"')
	if closing < 0 {
		return 0
	}

	return closing + 2
}

// matchesTag tells whether an If-Match or If-None-Match header names tag, or its gzip tag, or is "*". A strong
// comparison (If-Match, RFC 9110 §8.8.3.2) never matches a weak W/ tag; a weak one (If-None-Match) ignores W/.
func matchesTag(header, tag string, strong bool) bool {
	gzipped := gzipTag(tag)

	return slices.ContainsFunc(entityTags(header), func(candidate listedTag) bool {
		return (!strong || !candidate.weak) && namesTag(candidate.value, tag, gzipped)
	})
}

// namesTag tells whether a tag of a header is "*", the tag of the body, or its gzip tag.
func namesTag(candidate, tag, gzipped string) bool {
	return candidate == "*" || candidate == tag || candidate == gzipped
}

// representationHeaders describe a body, which a 304 does not send (RFC 9110 §15.4.5).
var representationHeaders = []string{"Content-Type", "Content-Language"}

// notModified sets the ETag of the body of a GET, the gzip one when the body is gzipped, and answers 304 without
// the body when If-None-Match names it. If-None-Match compares weakly (RFC 9110 §13.1.2): W/ is ignored.
func notModified(w http.ResponseWriter, r *http.Request, tag string, gzipped bool) bool {
	if !isReadMethod(r.Method) {
		return false
	}

	w.Header().Set("ETag", representationTag(tag, gzipped))

	if !matchesTag(r.Header.Get("If-None-Match"), tag, false) {
		return false
	}

	writeNotModified(w)

	return true
}

// writeNotModified answers 304 with the headers of the response, but none that describes a body.
func writeNotModified(w http.ResponseWriter) {
	for _, name := range representationHeaders {
		w.Header().Del(name)
	}

	w.WriteHeader(http.StatusNotModified)
}

// representationTag is the ETag of the body as it is sent: its gzip tag when it is gzipped.
func representationTag(tag string, gzipped bool) string {
	if gzipped {
		return gzipTag(tag)
	}

	return tag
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
// not exist. A write that carries either header runs its handler alone among the conditional writes of its resource
// in the process, its path without the version and with ids without leading zeros, so that two writes sent with one
// ETag never both pass. A write without these headers, a write through the path of another resource and a write of
// another instance of the API, unless Config.WriteLocker shares the locks, are not serialised with it.
func (r *Request) CheckPrecondition(current any) error {
	ifMatch, ifNoneMatch := r.Header.Get("If-Match"), r.Header.Get("If-None-Match")

	if ifMatch+ifNoneMatch == "" {
		return nil
	}

	tag, err := currentTag(current)
	if err != nil {
		return err
	}

	return failedPrecondition(ifMatch, ifNoneMatch, tag)
}

// currentTag is the ETag of the resource as a GET answers it, "" for a resource that does not exist.
func currentTag(current any) (string, error) {
	if current == nil {
		return "", nil
	}

	content, err := json.Marshal(envelope(current))
	if err != nil {
		return "", fmt.Errorf("orbel: the resource cannot be JSON: %w", err)
	}

	return entityTag(content), nil
}

// failedPrecondition is the 412 of a write whose If-Match does not name tag, or whose If-None-Match does; tag is
// "" when the path has no resource.
func failedPrecondition(ifMatch, ifNoneMatch, tag string) error {
	if matchFails(ifMatch, tag) {
		// One message whether the resource changed or does not exist: a 412 never tells which ids exist.
		return problem.New(http.StatusPreconditionFailed,
			"If-Match does not name the current version of the resource: read it again, then send its ETag.")
	}

	if noneMatchFails(ifNoneMatch, tag) {
		return problem.New(http.StatusPreconditionFailed,
			"If-None-Match matches the current resource: it was not changed.")
	}

	return nil
}

// matchFails tells whether If-Match is set and names neither the current resource nor any resource that exists.
func matchFails(ifMatch, tag string) bool {
	if ifMatch == "" {
		return false
	}

	return tag == "" || !matchesTag(ifMatch, tag, true)
}

// noneMatchFails tells whether If-None-Match names the current resource, which exists.
func noneMatchFails(ifNoneMatch, tag string) bool {
	if tag == "" {
		return false
	}

	return matchesTag(ifNoneMatch, tag, false)
}
