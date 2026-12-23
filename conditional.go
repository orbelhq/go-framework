package orbel

import (
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/v2/problem"
	"github.com/orbelhq/go-framework/v2/store"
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

// shownTag is the ETag of the body as it is sent: its gzip tag when it is gzipped.
func shownTag(tag string, isGzipped bool) string {
	if isGzipped {
		return gzipTag(tag)
	}

	return tag
}

// writeNotModified answers 304 with the headers of the response, but none that describes a body.
func writeNotModified(w http.ResponseWriter) {
	for _, name := range representationHeaders {
		w.Header().Del(name)
	}

	w.WriteHeader(http.StatusNotModified)
}

// Precondition checks the If-Match and the If-None-Match of a request against the row that a write changes, as a GET
// answers it, and answers 412 when the client has not seen its last version (RFC 9110 §13.1). The table compares while
// the row is locked, so that of two writes sent with one ETag, only one passes:
//
//	user, err := h.users.Update(r.Context(), in, orbel.Precondition(r, NewResponse))
//
// A request without these headers passes. The route declares it: orbel.Patch(...).Precondition().
func Precondition[T, View any](r *Request, view func(stored T) View) store.Check[T] {
	return func(stored T) error {
		if r.Header.Get("If-Match")+r.Header.Get("If-None-Match") == "" {
			return r.checksVersion()
		}

		shown := view(stored)

		content, err := json.Marshal(envelope(shown))
		if err != nil {
			return fmt.Errorf("orbel: the resource cannot be JSON: %w", err)
		}

		tag, err := resourceTag(shown, content)

		return cmp.Or(err, r.compareTag(tag))
	}
}

// VersionPrecondition is the Precondition of a model that has a version of its own, such as an aggregate, whose
// response is Versioned: a use case calls it with the version that it read, before it changes the model.
//
//	order, err := h.pay.Run(r.Context(), in.ID, orbel.VersionPrecondition[int](r))
//
// The write that follows still has to refuse a version that changed in the meantime: Change of the table does, as an
// UPDATE ... WHERE version = ? would.
func VersionPrecondition[Version int | string](r *Request) func(version Version) error {
	return func(version Version) error {
		tag, err := versionTag(fmt.Sprint(version))

		return cmp.Or(err, r.compareTag(tag))
	}
}

// Versioned is a response whose resource has a version of its own: its ETag is this version, "3", and not the hash of
// its JSON. A field tagged json:"-" keeps the version out of the JSON.
type Versioned interface {
	ResourceVersion() string
}

// resourceTag is the ETag of what a GET shows: the version that it names, or the tag of its JSON.
func resourceTag(shown any, content []byte) (string, error) {
	if versioned, ok := shown.(Versioned); ok {
		return versionTag(versioned.ResourceVersion())
	}

	return entityTag(content), nil
}

// versionTag is the ETag of a version, which holds what a tag may: printable ASCII without a space nor a quote.
func versionTag(version string) (string, error) {
	if strings.ContainsFunc(version, func(r rune) bool { return r <= ' ' || r == '"' || r > '~' }) {
		return "", fmt.Errorf("orbel: the version %q is not printable ASCII without a space nor a quote", version)
	}

	return `"` + version + `"`, nil
}

// checksVersion is the mistake of a handler that checks the precondition of a route which does not declare it: such a
// route answers 412 to every If-Match.
func (r *Request) checksVersion() error {
	if r.route.precondition == unchecked {
		return fmt.Errorf("orbel: %s checks If-Match: declare it with .Precondition()", r.route)
	}

	return nil
}

// checkCompared is the mistake of a handler that never compared the If-Match of a route which declares it: the client
// would believe that nobody else changed the resource.
func (r *Request) checkCompared() error {
	if r.route.precondition == unchecked || r.Header.Get("If-Match") == "" || r.compared.Load() {
		return nil
	}

	return fmt.Errorf("orbel: %s declares Precondition() but never compared If-Match", r.route)
}

func (r *Request) compareTag(tag string) error {
	r.compared.Store(true)

	return cmp.Or(r.checksVersion(), compareTags(r.Header.Get("If-Match"), r.Header.Get("If-None-Match"), tag))
}

// precondition is what a route does of If-Match.
type precondition int

const (
	// unchecked refuses it with 412: a client that sends it would believe that it was checked.
	unchecked precondition = iota
	// checked gives it to the handler.
	checked
	// required is checked, and answers 428 to a request without it (RFC 6585 §3).
	required
)

// refuseIfMatch answers a write that sends If-Match, or not, against what its route does of it.
func (route *Route) refuseIfMatch(r *http.Request) error {
	switch {
	case isReadMethod(r.Method):
		return nil
	case r.Header.Get("If-Match") == "":
		return route.precondition.refuseWithout()
	}

	return route.precondition.refuseWith()
}

// refuseWithout is the 428 of a route that needs If-Match.
func (p precondition) refuseWithout() error {
	if p != required {
		return nil
	}

	return problem.New(http.StatusPreconditionRequired,
		"Send If-Match with the ETag that a GET of the resource gives.")
}

// refuseWith is the 412 of a route that does not check If-Match.
func (p precondition) refuseWith() error {
	if p != unchecked {
		return nil
	}

	return problem.New(http.StatusPreconditionFailed,
		"This route does not check If-Match: send the request without it.")
}

// compareTags is the 412 of a write whose If-Match does not name the tag of the resource, or whose If-None-Match does.
func compareTags(ifMatch, ifNoneMatch, tag string) error {
	if ifMatch != "" && !matchesTag(ifMatch, tag, true) {
		return problem.New(http.StatusPreconditionFailed,
			"If-Match does not name the current version of the resource: read it again, then retry.")
	}

	if matchesTag(ifNoneMatch, tag, false) {
		return problem.New(http.StatusPreconditionFailed,
			"If-None-Match names the current version of the resource: it was not changed.")
	}

	return nil
}
