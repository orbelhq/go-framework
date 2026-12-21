package orbel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/internal/mcp"
	"github.com/orbelhq/go-framework/problem"
)

// mcpPath is the endpoint that serves the routes marked with MCP() as tools.
const mcpPath = "/mcp"

var notWord = regexp.MustCompile(`[^a-z0-9]+`)

// MCP exposes the route as a tool of POST /mcp, for AI agents: it runs through the same validation, sessions,
// route middlewares and handler as an HTTP request. Its name is get_v1_users_id for GET /v1/users/{id}; it panics
// when another tool already has that name, such as GET /v1/users/id, or when the route is already a tool.
func (route *Route) MCP() *Route {
	route.toolName = strings.ToLower(route.Method) + "_" + strings.Trim(notWord.ReplaceAllString(route.Path, "_"), "_")

	if _, taken := route.app.toolsByName[route.toolName]; taken {
		panic(fmt.Sprintf("orbel: the tool %s of %s %s is already a tool", route.toolName, route.Method, route.Path))
	}

	if route.app.toolsByName == nil {
		route.app.toolsByName = map[string]*Route{}
	}

	route.app.toolsByName[route.toolName] = route
	route.app.tools = append(route.app.tools, route)

	return route
}

// serveMCP answers POST /mcp when a route is a tool; it tells whether it answered.
func (a *App) serveMCP(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != mcpPath {
		return false
	}

	if len(a.tools) == 0 {
		return false
	}

	tools, err := a.toolsFor(r)
	if err != nil {
		a.writeError(w, r, err)

		return true
	}

	a.answerMCP(w, r, tools)

	return true
}

// answerMCP answers a JSON-RPC message of POST /mcp; a notification gets 202 and no body.
func (a *App) answerMCP(w http.ResponseWriter, r *http.Request, tools routeTools) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		a.writeError(w, r, problem.New(http.StatusMethodNotAllowed, "Send MCP messages with POST."))

		return
	}

	content, err := readMessage(w, r)
	if err != nil {
		a.writeError(w, r, err)

		return
	}

	response := mcp.Server{Version: Version, Tools: tools}.Respond(r.Context(), content)

	if response == nil {
		w.WriteHeader(http.StatusAccepted)

		return
	}

	a.writeJSON(w, r, http.StatusOK, response)
}

// readMessage reads the JSON-RPC message of POST /mcp. It must be sent as application/json, which a page of another
// site cannot send without a CORS preflight, and from no other origin than the API itself: a browser tab of another
// site, or of a DNS name rebound to a local API, never calls a tool.
func readMessage(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	if media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); media != "application/json" {
		return nil, problem.New(http.StatusUnsupportedMediaType, "Send MCP messages as application/json.")
	}

	if origin := r.Header.Get("Origin"); origin != "" && !sameOrigin(origin, r.Host) {
		return nil, problem.New(http.StatusForbidden, "MCP messages from another origin are refused.")
	}

	return readBody(w, r)
}

// sameOrigin tells whether the Origin header names the host the request was sent to.
func sameOrigin(origin, host string) bool {
	parsed, err := url.Parse(origin)

	return err == nil && parsed.Host != "" && strings.EqualFold(parsed.Host, host)
}

// tools are the routes marked with MCP() that the request may call: a route that requires a session is only
// listed for a request that has one. The session is read once; a cache that fails answers 500.
func (a *App) toolsFor(r *http.Request) (routeTools, error) {
	session, err := a.session(r)

	if _, refused := errors.AsType[*problem.Error](err); err != nil && !refused {
		return routeTools{}, err
	}

	return routeTools{app: a, signedIn: session != nil, request: r}, nil
}

// routeTools are the routes marked with MCP(), called with the headers of the /mcp request.
type routeTools struct {
	app      *App
	signedIn bool
	request  *http.Request
}

// allows tells whether the request may call the tool of the route.
func (t routeTools) allows(route *Route) bool {
	return t.signedIn || !route.requiresSession
}

func (t routeTools) List() []mcp.Tool {
	var tools []mcp.Tool

	for _, route := range t.app.tools {
		if t.allows(route) {
			tools = append(tools, mcp.Tool{
				Name: route.toolName, Title: route.summary, Description: route.summary, InputSchema: route.inputSchema(),
				Annotations: map[string]any{"readOnlyHint": route.Method == http.MethodGet},
			})
		}
	}

	return tools
}

// Call runs the tool as the HTTP request of its path, through the middlewares of app.Use again: one that guards a
// path, such as /v1/admin, sees the path of the tool, not /mcp, so that a tool never bypasses it. A Throttle of
// app.Use therefore counts the /mcp request and the tool call. Path arguments that are missing, empty or that lead
// to another route (an id that is not an integer, a value with a slash) are invalid arguments: a tool only ever
// calls its own route.
func (t routeTools) Call(ctx context.Context, name string, arguments map[string]any) (mcp.Result, error) {
	route, ok := t.app.toolsByName[name]
	if !ok || !t.allows(route) {
		return mcp.Result{}, mcp.ErrUnknownTool
	}

	request := t.toRequest(ctx, route, arguments)

	if matched, _, _ := t.app.match(route.Method, resolveVersion(request)); matched != route {
		return mcp.Result{}, mcp.ErrInvalidArguments
	}

	response := newResponseBuffer()
	t.app.routesHandler().ServeHTTP(response, request)

	result := mcp.Text(response.body.String(), response.status >= http.StatusBadRequest)

	var structured map[string]any

	if json.Unmarshal(response.body.Bytes(), &structured) == nil {
		result.StructuredContent = structured
	}

	return result, nil
}

// toRequest is the HTTP request of a tool call: the path parameters in the path, the other arguments in the query
// string of a GET or in the JSON body.
func (t routeTools) toRequest(ctx context.Context, route *Route, arguments map[string]any) *http.Request {
	params, rest := map[string]string{}, map[string]any{}

	for name, value := range arguments {
		if route.hasParameter(name) {
			params[name] = toText(value)
		} else {
			rest[name] = value
		}
	}

	target := &url.URL{
		Path:    route.path(func(name string) string { return params[name] }),
		RawPath: route.path(func(name string) string { return url.PathEscape(params[name]) }),
	}
	body := []byte{}

	if route.Method == http.MethodGet {
		target.RawQuery = encodeQuery(rest)
	} else if len(rest) > 0 {
		body, _ = json.Marshal(rest)
	}

	request := t.request.Clone(ctx)
	request.Method, request.URL, request.RequestURI = route.Method, target, ""
	request.Body, request.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	request.Header.Set("Content-Type", "application/json")
	// The result is put in the JSON-RPC answer as text: it must not be compressed.
	request.Header.Del("Accept-Encoding")

	return request
}

func (route *Route) hasParameter(name string) bool {
	return slices.ContainsFunc(route.parameters, func(parameter parameter) bool { return parameter.name == name })
}

// inputSchema is the JSON schema of the arguments: the path parameters and the fields of the rules.
func (route *Route) inputSchema() map[string]any {
	schema := bodySchema(route.rules)
	properties, _ := schema["properties"].(JSON)
	required, _ := schema["required"].([]string)

	if route.paginated {
		for name, schema := range pageParameters() {
			properties[name] = schema
		}
	}

	for _, parameter := range route.pathParameters() {
		name, _ := parameter["name"].(string)
		properties[name] = parameter["schema"]
		required = append([]string{name}, required...)
	}

	if len(required) > 0 {
		schema["required"] = required
	}

	return schema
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
