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

	"github.com/orbelhq/go-framework/internal/mcp"
)

// toRequest is the HTTP request of a tool call: the path parameters in the path, the other arguments in the query
// string of a GET or in the JSON body.
func (t routeTools) toRequest(ctx context.Context, route *Route, arguments map[string]any) *http.Request {
	params, rest := route.splitArguments(arguments)
	request := t.request.Clone(ctx)
	request.Method, request.URL, request.RequestURI = route.Method, route.target(params), ""
	body := encodeArguments(request, rest)
	request.Body, request.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	request.Header.Set("Content-Type", "application/json")
	// The result is put in the JSON-RPC answer as text: it must not be compressed.
	request.Header.Del("Accept-Encoding")

	return request
}

// splitArguments are the path parameters, as text, and the other arguments.
func (route *Route) splitArguments(arguments map[string]any) (map[string]string, map[string]any) {
	rest, params := maps.Clone(arguments), maps.Clone(arguments)
	maps.DeleteFunc(rest, func(name string, _ any) bool { return route.hasParameter(name) })
	maps.DeleteFunc(params, func(name string, _ any) bool { return !route.hasParameter(name) })
	texts := make(map[string]string, len(params))

	for name, value := range params {
		texts[name] = toText(value)
	}

	return texts, rest
}

// target is the URL of the route with the path parameters, decoded in Path and escaped in RawPath.
func (route *Route) target(params map[string]string) *url.URL {
	return &url.URL{
		Path:    route.path(func(name string) string { return params[name] }),
		RawPath: route.path(func(name string) string { return url.PathEscape(params[name]) }),
	}
}

// encodeArguments puts the arguments in the query string of a GET, and returns the JSON body of another method.
func encodeArguments(request *http.Request, arguments map[string]any) []byte {
	if request.Method == http.MethodGet {
		request.URL.RawQuery = encodeQuery(arguments)

		return []byte{}
	}

	if len(arguments) == 0 {
		return []byte{}
	}

	body, _ := json.Marshal(arguments)

	return body
}

func (route *Route) hasParameter(name string) bool {
	return slices.ContainsFunc(route.parameters, func(parameter parameter) bool { return parameter.name == name })
}

func encodeQuery(arguments map[string]any) string {
	query := url.Values{}

	for name, value := range arguments {
		query.Set(name, toText(value))
	}

	return query.Encode()
}

func toText(value any) string {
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

func newResponseBuffer() *responseBuffer {
	return &responseBuffer{header: http.Header{}, status: http.StatusOK}
}

func (b *responseBuffer) Header() http.Header { return b.header }

func (b *responseBuffer) WriteHeader(status int) { b.status = status }

func (b *responseBuffer) Write(content []byte) (int, error) { return b.body.Write(content) }

// result is the response as the result of a tool: its body as text, an error from 400, and its JSON object as
// structured content.
func (b *responseBuffer) result() mcp.Result {
	result := mcp.Text(b.body.String(), b.status >= http.StatusBadRequest)

	var structured map[string]any

	if json.Unmarshal(b.body.Bytes(), &structured) == nil {
		result.StructuredContent = structured
	}

	return result
}
