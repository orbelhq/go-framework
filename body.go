package orbel

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/v3/internal/validation"
	"github.com/orbelhq/go-framework/v3/problem"
)

const (
	// maxBody is the largest JSON body read, 128 KiB, unless the route sets another limit.
	maxBody = 128 << 10
	// maxRawBody is the largest body a raw handler of App.Handle reads, 1 MiB, unless the route sets another limit: a
	// webhook body runs larger than the JSON of a request, and a GET of metrics or a profile reads none.
	maxRawBody = 1 << 20
	// maxDepth is the most arrays and objects that a JSON body nests in one another.
	maxDepth = 32
)

var uploadType = reflect.TypeFor[*multipart.FileHeader]()

// readBody reads the body of a route that takes one: the form and files of multipart/form-data, or JSON.
func (route *mountedRoute) readBody(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	if !takesBody(route.Method) {
		return nil, nil
	}

	if err := cmp.Or(refuseCoding(r), refuseCharset(r)); err != nil {
		return nil, err
	}

	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if media == "multipart/form-data" && route.takesFiles() {
		return route.readForm(w, r)
	}

	return route.readJSON(w, r)
}

// refuseCoding is the 415 of a compressed body: a small one could hold a huge one (RFC 9110 §8.4).
func refuseCoding(r *http.Request) error {
	if coding := r.Header.Get("Content-Encoding"); coding == "" || strings.EqualFold(coding, "identity") {
		return nil
	}

	return problem.New(http.StatusUnsupportedMediaType, "Send the body without a Content-Encoding.").
		WithHeader("Accept-Encoding", "identity")
}

// refuseCharset is the 415 of a body in another charset than UTF-8, which would be read wrong, or refused with a reason
// that hides the real one.
func refuseCharset(r *http.Request) error {
	_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if slices.Contains([]string{"", "utf-8", "utf8", "us-ascii"}, strings.ToLower(params["charset"])) {
		return nil
	}

	return problem.New(http.StatusUnsupportedMediaType, "Send the body in UTF-8.")
}

// takesFiles tells whether the body of the route is a form with files.
func (route *mountedRoute) takesFiles() bool {
	return route.input.body.rules.TakesFiles()
}

// readJSON reads a JSON body. A declared type that is not JSON is refused even without a body: a form of another site
// always declares one. An empty body is an empty input, and a body that declares no type is refused.
func (route *mountedRoute) readJSON(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if !mayBeJSON(media) {
		return nil, route.unsupportedMedia()
	}

	content, err := readLimited(http.MaxBytesReader(w, r.Body, cmp.Or(route.maxBody, maxBody)))
	if err != nil || len(bytes.TrimSpace(content)) == 0 {
		return nil, err
	}

	if media == "" {
		return nil, route.unsupportedMedia()
	}

	return decode(content)
}

// patches are the media types of a list of changes, not of an object.
var patches = []string{"application/json-patch+json", "application/merge-patch+json"}

// mayBeJSON tells whether a media type is JSON, or missing: application/json, or a type with the +json suffix of RFC
// 6839 such as application/vnd.api+json. The two formats of patch are not: their fields are not those of the resource
// (RFC 6902), or their null removes one (RFC 7396).
func mayBeJSON(media string) bool {
	if slices.Contains(patches, media) {
		return false
	}

	return media == "" || media == "application/json" || strings.HasPrefix(media,
		"application/") && strings.HasSuffix(media, "+json")
}

// unsupportedMedia is the 415 of a body that is neither JSON nor, on a route that takes files, a multipart form. A
// PATCH also names the type that it takes (RFC 5789 §2.2).
func (route *mountedRoute) unsupportedMedia() error {
	detail := "Send the body as application/json."

	if route.takesFiles() {
		detail = "Send the body as application/json, or multipart/form-data with files."
	}

	refused := problem.New(http.StatusUnsupportedMediaType, detail)
	if route.Method == http.MethodPatch {
		return refused.WithHeader("Accept-Patch", route.mediaTypes())
	}

	return refused
}

// mediaTypes are those of the body that the route reads, for Accept-Patch.
func (route *mountedRoute) mediaTypes() string {
	if route.takesFiles() {
		return "application/json, multipart/form-data"
	}

	return "application/json"
}

// decode reads a JSON object in one pass, its numbers kept as json.Number for the validation to read by the kind of
// their field: a body that is not JSON, or holds more than one value, answers 400, and so does JSON that is not an
// object.
func decode(content []byte) (map[string]any, error) {
	var input map[string]any

	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	err := decoder.Decode(&input)

	if isNotObject(input, err) {
		return nil, problem.New(http.StatusBadRequest, "The request body must be a JSON object.")
	}

	if !endsAfter(decoder, err) || !validation.IsJSONText(content) {
		return nil, problem.New(http.StatusBadRequest, "The request body is not valid JSON.")
	}

	return input, nil
}

// isNotObject tells whether the decoded JSON is another value than an object: an array, text, a number or null.
func isNotObject(input map[string]any, err error) bool {
	_, mismatch := errors.AsType[*json.UnmarshalTypeError](err)

	return mismatch || err == nil && input == nil
}

// endsAfter tells whether the value decoded without error and nothing follows it.
func endsAfter(decoder *json.Decoder, err error) bool {
	_, trailing := decoder.Token()

	return err == nil && errors.Is(trailing, io.EOF)
}

// readLimited reads a JSON body, and answers 413 beyond its limit: the server then closes the connection. A body cut
// short by the client, or nested too deep, answers 400.
func readLimited(body io.Reader) ([]byte, error) {
	content, err := io.ReadAll(body)
	if err != nil {
		return nil, bodyError(err)
	}

	if depthOf(content) > maxDepth {
		return nil, problem.New(http.StatusBadRequest,
			fmt.Sprintf("The request body nests more than %d arrays or objects.", maxDepth))
	}

	return content, nil
}

// tooLargeBody is the 413 of a body beyond its limit.
func tooLargeBody(beyond *http.MaxBytesError) error {
	return problem.New(http.StatusRequestEntityTooLarge,
		fmt.Sprintf("The request body is larger than %d bytes.", beyond.Limit))
}

// bodyError is the 413 of a body beyond its limit, the 400 of one that cannot be read.
func bodyError(err error) error {
	if beyond, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		return tooLargeBody(beyond)
	}

	return problem.New(http.StatusBadRequest, "The request body could not be read.").WithCause(err)
}

// depthOf is the most arrays and objects that the JSON nests in one another, read in one pass without a copy.
func depthOf(content []byte) int {
	var scan nesting

	for _, character := range content {
		scan.read(character)
	}

	return scan.deepest
}

// nesting counts the arrays and objects open in a JSON text, those of a string left out.
type nesting struct {
	depth, deepest    int
	inString, escaped bool
}

// read reads one character.
func (n *nesting) read(character byte) {
	switch {
	case n.escaped:
		n.escaped = false
	case n.inString:
		n.escaped = character == '\\'
		n.inString = character != '"'
	default:
		n.open(character)
	}
}

// open reads a character out of a string.
func (n *nesting) open(character byte) {
	switch character {
	case '"':
		n.inString = true
	case '{', '[':
		n.depth++
		n.deepest = max(n.deepest, n.depth)
	case '}', ']':
		n.depth--
	}
}

// limitedRaw caps the body that a raw handler of App.Handle reads at route.maxBody, or maxRawBody by default, so that a
// webhook that reads every byte of its body never reads one without end. MaxBytesReader leaves the bytes themselves as
// they are, so a signature over them still verifies; a read past the cap gives *http.MaxBytesError, for the handler to
// answer 413.
func limitedRaw(route *mountedRoute) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, cmp.Or(route.maxBody, maxRawBody))

		route.raw.ServeHTTP(w, r)
	})
}

// RawRoute is a route of App.Handle, whose handler does the rest itself: it has none of the checks of a Route.
type RawRoute struct{ route *mountedRoute }

// MaxBody lets the handler read a body of up to this number of bytes, rather than 1 MiB.
func (r RawRoute) MaxBody(bytes int64) {
	r.route.maxBody = bytes
}

// Deadline ends the context of the handler with the time of a request, 2 seconds before Timeouts.Write: a query that
// waits for a database that is frozen then gives its connection back, and the handler has the time to answer 503. Leave
// it out for a stream that extends its time with http.ResponseController. It comes before MaxBody:
//
//	app.Handle("POST", "/hooks", hook).Deadline().MaxBody(10 << 20)
func (r RawRoute) Deadline() RawRoute {
	r.route.isBounded = true

	return r
}
