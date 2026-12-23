package orbel

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/http"
	"strings"

	"github.com/orbelhq/go-framework/internal/validation"
	"github.com/orbelhq/go-framework/problem"
	"github.com/orbelhq/go-framework/store"
)

const (
	// maxBody is the largest JSON body read, 128 KiB, unless the route sets another limit.
	maxBody = 128 << 10
	// maxDepth is the most arrays and objects that a JSON body nests in one another.
	maxDepth = 32
)

// readInput reads the query string of a GET or HEAD, the form and files of multipart/form-data, the JSON body
// otherwise.
func readInput(w http.ResponseWriter, r *http.Request, route *Route) (map[string]any, error) {
	if isReadMethod(r.Method) {
		return readQuery(r, route.rules), nil
	}

	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if isForm(media, route.rules) {
		return readForm(w, r, route.rules)
	}

	return readJSON(w, r, media, route)
}

// readQuery reads the query string. An empty text is not sent, unlike in a body: ?name= filters nothing.
func readQuery(r *http.Request, rules validation.Rules) map[string]any {
	sent := validation.Cast(r.URL.Query(), rules)
	maps.DeleteFunc(sent, func(_ string, value any) bool { return value == "" })

	return sent
}

// isForm tells whether the body is a multipart form that the route reads: one that takes files.
func isForm(media string, rules validation.Rules) bool {
	return media == "multipart/form-data" && rules.TakesFiles()
}

// readJSON reads a JSON body. A declared type that is not JSON is refused even without a body: a form of another
// site always declares one.
func readJSON(w http.ResponseWriter, r *http.Request, media string, route *Route) (map[string]any, error) {
	if refuses(media) {
		return nil, unsupportedMedia(route.rules)
	}

	content, err := readBody(w, r, route.maxBody)
	if err != nil {
		return nil, err
	}

	return decodeBody(content, media, route.rules)
}

// decodeBody decodes a body that is JSON or that declares no type: an empty body is an empty input, and a body that
// declares no type is refused.
func decodeBody(content []byte, media string, rules validation.Rules) (map[string]any, error) {
	if len(bytes.TrimSpace(content)) == 0 {
		return map[string]any{}, nil
	}

	if media == "" {
		return nil, unsupportedMedia(rules)
	}

	return decode(content)
}

// refuses tells whether a declared media type is not JSON.
func refuses(media string) bool {
	return media != "" && !isJSON(media)
}

// isJSON tells whether a media type is JSON: application/json, or a type with the +json suffix of RFC 6839 such as
// application/merge-patch+json.
func isJSON(media string) bool {
	return media == "application/json" || strings.HasPrefix(media, "application/") && strings.HasSuffix(media, "+json")
}

// unsupportedMedia is the 415 of a body that is neither JSON nor, on a route that takes files, a multipart form.
func unsupportedMedia(rules validation.Rules) error {
	detail := "Send the body as application/json."

	if rules.TakesFiles() {
		detail = "Send the body as application/json, or multipart/form-data with files."
	}

	return problem.New(http.StatusUnsupportedMediaType, detail)
}

// decode reads a JSON object in one pass, its numbers kept as json.Number for the validation to read by the kind of
// their field: a body that is not JSON, or holds more than one value, answers 400, and so does JSON that is not an
// object.
func decode(content []byte) (map[string]any, error) {
	var input map[string]any

	decoder := numberDecoder(content)
	err := decoder.Decode(&input)

	if isNotObject(input, err) {
		return nil, problem.New(http.StatusBadRequest, "The request body must be a JSON object.")
	}

	if !endsAfter(decoder, err) {
		return nil, problem.New(http.StatusBadRequest, "The request body is not valid JSON.")
	}

	return input, nil
}

// numberDecoder decodes the content with its numbers kept as json.Number.
func numberDecoder(content []byte) *json.Decoder {
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()

	return decoder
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

// readBody reads a JSON body up to a limit in bytes, and answers 413 beyond: the server then closes the connection. A
// body cut short by the client, or nested too deep, answers 400.
func readBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, error) {
	content, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		return nil, bodyError(err)
	}

	if depthOf(content) > maxDepth {
		return nil, problem.New(http.StatusBadRequest,
			fmt.Sprintf("The request body nests more than %d arrays or objects.", maxDepth))
	}

	return content, nil
}

// bodyError is the 413 of a body beyond its limit, the 400 of one that cannot be read.
func bodyError(err error) error {
	if beyond, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		return problem.New(http.StatusRequestEntityTooLarge,
			fmt.Sprintf("The request body is larger than %d bytes.", beyond.Limit))
	}

	return problem.New(http.StatusBadRequest, "The request body could not be read.").WithCause(err)
}

// The places of a scan of JSON: out of a string, in one, and after a backslash in one.
const (
	outside = iota
	inString
	escaped
)

var (
	// nesting is what a character adds to the depth: a bracket of a string adds nothing.
	nesting = [3][256]int{outside: {'{': 1, '[': 1, '}': -1, ']': -1}}
	// marks are the characters that change the place, by their column in nextPlace: 0 for any other character.
	marks = [256]uint8{'"': 1, '\\': 2}
	// nextPlace is the place after any other character, a quote or a backslash.
	nextPlace = [3][3]int{
		outside:  {outside, inString, outside},
		inString: {inString, outside, escaped},
		escaped:  {inString, inString, inString},
	}
)

// depthOf is the most arrays and objects that the JSON nests in one another, read in one pass without a copy.
func depthOf(content []byte) int {
	depth, deepest, place := 0, 0, outside

	for _, character := range content {
		depth += nesting[place][character]
		deepest = max(deepest, depth)
		place = nextPlace[place][marks[character]]
	}

	return deepest
}

// invalidInput is the 422 of an input, with the errors of each field: those of the rules, or a value that passed
// them but does not fit the Go type of its field, such as ["a", 1] for a []string.
func invalidInput(errs validation.Errors) *problem.Error {
	return problem.New(http.StatusUnprocessableEntity, "The request is invalid.").WithExtension("errors", errs)
}

// prepare checks the session and the input of the request, then gives it to the handler.
func (a *App) prepare(w http.ResponseWriter, r *http.Request, route *Route) (*Request, error) {
	session, err := a.authenticate(r, route)
	if err != nil {
		return nil, err
	}

	request, err := a.readRequest(w, r, route)
	if err != nil {
		return nil, err
	}

	request.session = session

	return request, nil
}

// readRequest is the request a handler gets: its validated input, bound to the struct of the route, and its page.
func (a *App) readRequest(w http.ResponseWriter, r *http.Request, route *Route) (*Request, error) {
	raw, err := readInput(w, r, route)
	if err != nil {
		return nil, err
	}

	page, err := route.pageOf(r)
	if err != nil {
		return nil, err
	}

	return a.bindRequest(&Request{Request: r, route: route, page: page}, raw)
}

// pageOf is the page that the query string of a paginated read asks, the first page otherwise.
func (route *Route) pageOf(r *http.Request) (store.PageRequest, error) {
	if !route.paginated || !isReadMethod(r.Method) {
		return store.PageRequest{Number: 1, Size: store.DefaultPageSize}, nil
	}

	return readPage(r)
}

// bindRequest validates the input of the request and binds it to the struct of its route.
func (a *App) bindRequest(request *Request, raw map[string]any) (*Request, error) {
	valid, err := a.validate(request.Request, request.route, raw)
	if err != nil {
		return nil, err
	}

	if request.input, err = request.route.input.bind(valid); err != nil {
		return nil, err
	}

	return request, nil
}

// validate checks the input against the rules of the route, and answers 422 with the errors of each field.
func (a *App) validate(r *http.Request, route *Route, raw map[string]any) (map[string]any, error) {
	valid, errs, err := a.validator.Validate(r.Context(), raw, route.rules, route.ownID(r))
	if err != nil || len(errs) == 0 {
		return valid, err
	}

	return nil, invalidInput(errs)
}
