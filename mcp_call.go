package orbel

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"

	"github.com/orbelhq/go-framework/v3/internal/mcp"
	"github.com/orbelhq/go-framework/v3/internal/validation"
)

// requestOf is the HTTP request of a tool call: each argument in the path, in the query string or in the JSON body, as
// the input of the route says.
func (t routeTools) requestOf(ctx context.Context, route *mountedRoute, arguments map[string]any) *http.Request {
	sent := route.sort(arguments)
	request := t.request.Clone(ctx)
	request.Method, request.RequestURI = route.Method, ""
	request.URL = &url.URL{
		Path:     pathOf(route.segments, func(name string) string { return sent.path[name] }),
		RawPath:  pathOf(route.segments, func(name string) string { return url.PathEscape(sent.path[name]) }),
		RawQuery: sent.query.Encode(),
	}

	// The arguments were decoded from JSON.
	body, _ := json.Marshal(sent.body)
	request.Body, request.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	setCallHeaders(request.Header)

	return request
}

// sentArguments are the arguments of a tool call by the part of the request that carries them.
type sentArguments struct {
	path  map[string]string
	query url.Values
	body  map[string]any
}

// sort gives each argument to a part of the request: the path and the query take those that the route names, and the
// body the others, whose route judges them.
func (route *mountedRoute) sort(arguments map[string]any) sentArguments {
	sent := sentArguments{path: map[string]string{}, query: url.Values{}, body: map[string]any{}}
	maps.Copy(sent.body, arguments)

	for _, parameter := range parametersOf(route.segments) {
		sent.path[parameter.name] = toText(arguments[parameter.name])
		delete(sent.body, parameter.name)
	}

	for _, name := range route.queryNames() {
		field, _ := route.input.query.rules.Field(name)
		sent.query[name] = queryTexts(field, arguments[name])
		delete(sent.body, name)
	}

	return sent
}

// messageHeaders are the headers of the /mcp request that describe its own message or condition its own answer
// (RFC 9110 §8, §12.5, §13.1, §14.2). A tool call has another body, and its result goes in the JSON-RPC answer as
// text: it is never conditional, partial nor compressed.
var messageHeaders = []string{
	"If-Match", "If-None-Match", "If-Modified-Since", "If-Unmodified-Since", "If-Range", "Range",
	"Accept", "Accept-Encoding", "Content-Encoding", "Content-Length",
}

// setCallHeaders gives the request of a tool call the headers of the /mcp request, except those of its message.
func setCallHeaders(header http.Header) {
	for _, name := range messageHeaders {
		header.Del(name)
	}

	header.Set("Content-Type", "application/json")
}

// queryTexts are the values of an argument in a query string: none for null, which a query string cannot hold, one
// for each element of an array given to an array field, and the text of any other value, which the route judges.
func queryTexts(field validation.Field, value any) []string {
	if value == nil {
		return nil
	}

	if elements, spread := spreadOf(field, value); spread {
		return elementTexts(elements)
	}

	return []string{toText(value)}
}

// spreadOf is the array given to an array field, whose elements are values of their own in a query string.
func spreadOf(field validation.Field, value any) ([]any, bool) {
	elements, isArray := value.([]any)

	return elements, isArray && field.Kind == validation.Array
}

// elementTexts are the texts of the elements of an array but null, which a query string cannot hold, and one empty
// text when none is left, which the route reads as the empty array. An empty text is no element either.
func elementTexts(elements []any) []string {
	elements = slices.DeleteFunc(elements, func(element any) bool { return element == nil })
	texts := make([]string, max(len(elements), 1))

	for i, element := range elements {
		texts[i] = toText(element)
	}

	return texts
}

// toText is the value as a path or a query string writes it, empty for null.
func toText(value any) string {
	if value == nil {
		return ""
	}

	if text, ok := value.(string); ok {
		return text
	}

	encoded, _ := json.Marshal(value)

	return string(encoded)
}

// responseBuffer keeps the response of a tool call in memory, to hand it to the MCP client.
type responseBuffer struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (b *responseBuffer) Header() http.Header { return b.header }

func (b *responseBuffer) WriteHeader(status int) { b.status = status }

func (b *responseBuffer) Write(content []byte) (int, error) { return b.body.Write(content) }

// result is the response as the result of a tool: its body as text, an error from 400, and its JSON object as
// structured content.
func (b *responseBuffer) result() mcp.Result {
	result := mcp.Result{Text: b.body.String(), IsError: b.status >= http.StatusBadRequest}

	var structured map[string]any

	if json.Unmarshal(b.body.Bytes(), &structured) == nil {
		result.Structured = structured
	}

	return result
}
