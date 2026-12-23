package orbel

import (
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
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

// shownTag is the ETag of the body as it is sent: its gzip tag when it is gzipped.
func shownTag(tag string, isGzipped bool) string {
	if isGzipped {
		return gzipTag(tag)
	}

	return tag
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

// IfMatchVersion is the version that the client saw, for a use case that compares it itself and refuses with an error
// of its own domain:
//
//	expected, sent, err := orbel.IfMatchVersion[int](r)
//	if err != nil {
//		return Response{}, err
//	}
//
// sent is false without If-Match, and for If-Match: *, which any version matches. The error is a 412 for a tag that no
// version has, and a 400 for a list of versions, which a use case cannot compare as one. The route declares
// .Precondition(), and its response is Versioned.
func IfMatchVersion[Version int | string](r *Request) (version Version, sent bool, err error) {
	r.compared.Store(true)

	header := r.Header.Get("If-Match")
	if err := r.checksVersion(); err != nil || header == "" {
		return version, false, err
	}

	tag, err := onlyTag(entityTags(header))
	if err != nil || tag == "*" {
		return version, false, err
	}

	version, err = versionOf[Version](tag)

	return version, err == nil, err
}

// onlyTag is the tag of an If-Match that names one. A weak tag never matches (RFC 9110 §13.1.1).
func onlyTag(tags []listedTag) (string, error) {
	if len(tags) > 1 {
		return "", problem.New(http.StatusBadRequest, "Send one ETag in If-Match: this route compares one version.")
	}

	if len(tags) == 0 || tags[0].weak {
		return "", staleVersion()
	}

	return tags[0].value, nil
}

// versionOf is the version that a tag names, gzipped or not: a 412 when no version is written so.
func versionOf[Version int | string](tag string) (version Version, err error) {
	text := strings.TrimSuffix(strings.Trim(tag, `"`), "-gzip")

	switch read := any(&version).(type) {
	case *int:
		*read, _ = strconv.Atoi(text)
	case *string:
		*read = text
	}

	if fmt.Sprint(version) != text {
		return version, staleVersion()
	}

	return version, nil
}

// Versioned is a response whose resource has a version of its own: its ETag is this version, "3", and not the hash of
// its JSON. A field tagged json:"-" keeps the version out of the JSON.
//
// The tag is then as strong as the version: a release that writes other JSON for the same version keeps the tag, and a
// client that sends it in If-None-Match gets 304 until the resource changes. Raise the versions in a migration when the
// clients must read the new JSON at once.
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

// versionTag is the ETag of a version, which holds what a tag may: printable ASCII without a space nor a quote. The end
// "-gzip" is that of the tag of a compressed answer.
func versionTag(version string) (string, error) {
	isRefused := strings.ContainsFunc(version, func(r rune) bool { return r <= ' ' || r == '"' || r > '~' })
	if isRefused || strings.HasSuffix(version, "-gzip") {
		return "", fmt.Errorf("orbel: the version %q holds a space, a quote or no ASCII, or ends with -gzip", version)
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

// compareTags is the 412 of a write whose If-Match does not name the tag of the resource, or whose If-None-Match does.
func compareTags(ifMatch, ifNoneMatch, tag string) error {
	if ifMatch != "" && !matchesTag(ifMatch, tag, true) {
		return staleVersion()
	}

	if matchesTag(ifNoneMatch, tag, false) {
		return problem.New(http.StatusPreconditionFailed,
			"If-None-Match names the current version of the resource: it was not changed.")
	}

	return nil
}

// staleVersion is the 412 of an If-Match that does not name the resource as it is.
func staleVersion() error {
	return problem.New(http.StatusPreconditionFailed,
		"If-Match does not name the current version of the resource: read it again, then retry.")
}
