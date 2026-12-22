package orbel

import (
	"context"
	"errors"
	"fmt"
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
// route middlewares and handler as an HTTP request, with the credentials and headers of the /mcp request. An array
// argument of a GET is one value of the query string per element, and so it holds no null nor empty text. Its name
// is get_v1_users_id for GET /v1/users/{id}; it panics when another tool already has that name, such as
// GET /v1/users/id, or when the route is already a tool.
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
	if !a.servesMCP(r.URL.Path) {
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

// servesMCP tells whether the path is /mcp and a route is a tool.
func (a *App) servesMCP(path string) bool {
	return path == mcpPath && len(a.tools) > 0
}

// answerMCP answers a JSON-RPC message of POST /mcp.
func (a *App) answerMCP(w http.ResponseWriter, r *http.Request, tools routeTools) {
	content, err := a.readMessage(w, r)
	if err != nil {
		a.writeError(w, r, err)

		return
	}

	a.writeAnswer(w, r, mcp.Server{Version: Version, Tools: tools}.Respond(r.Context(), content))
}

// writeAnswer writes the JSON-RPC answer; a notification gets 202 and no body.
func (a *App) writeAnswer(w http.ResponseWriter, r *http.Request, response *mcp.Response) {
	if response == nil {
		w.WriteHeader(http.StatusAccepted)

		return
	}

	a.writeJSON(w, r, http.StatusOK, response)
}

// readMessage reads the JSON-RPC message of POST /mcp.
func (a *App) readMessage(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)

		return nil, problem.New(http.StatusMethodNotAllowed, "Send MCP messages with POST.")
	}

	if err := a.checkSender(r); err != nil {
		return nil, err
	}

	return readBody(w, r, maxBody)
}

// checkSender refuses a message that is not sent as application/json, which a page of another site cannot send
// without a CORS preflight, or that comes from another origin than the API itself: a browser tab of another site,
// or of a DNS name rebound to a local API, never calls a tool.
func (a *App) checkSender(r *http.Request) error {
	if media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); media != "application/json" {
		return problem.New(http.StatusUnsupportedMediaType, "Send MCP messages as application/json.")
	}

	if a.isForeign(r) {
		return problem.New(http.StatusForbidden, "MCP messages from another origin are refused.")
	}

	return nil
}

// isForeign tells whether the request names another origin than the host it was sent to, or a host that is not one of
// the API: the DNS name of another site, rebound to the address of the API, is both the origin and the host.
func (a *App) isForeign(r *http.Request) bool {
	origin := r.Header.Get("Origin")

	return origin != "" && (!sameOrigin(origin, r.Host) || !a.ownsHost(r.Host))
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

// routeTools are the routes marked with MCP(), called with the headers of the /mcp request but those of its own
// message: If-Match, If-None-Match, Range or Accept-Encoding of /mcp never condition a tool call.
type routeTools struct {
	app      *App
	signedIn bool
	request  *http.Request
}

// allows tells whether the request may call the tool of the route.
func (t routeTools) allows(route *Route) bool {
	return t.signedIn || !route.requiresSession
}

// List is the tools that the request may call: an empty list when it may call none.
func (t routeTools) List() []mcp.Tool {
	allowed := slices.DeleteFunc(slices.Clone(t.app.tools), func(route *Route) bool { return !t.allows(route) })
	tools := make([]mcp.Tool, len(allowed))

	for i, route := range allowed {
		tools[i] = route.tool()
	}

	return tools
}

// tool describes the tool of the route to the agent.
func (route *Route) tool() mcp.Tool {
	reads := route.Method == http.MethodGet

	return mcp.Tool{
		Name: route.toolName, Title: route.summary, Description: route.summary, InputSchema: route.inputSchema(),
		Annotations: map[string]any{"readOnlyHint": reads, "destructiveHint": !reads},
	}
}

// Call runs the tool as the HTTP request of its path, through the middlewares of app.Use again: one that guards a
// path, such as /v1/admin, sees the path of the tool, not /mcp, so that a tool never bypasses it. A Throttle of
// app.Use counted the /mcp request and does not count the tool call again; one on the route counts it. Path
// arguments that are missing, empty or that lead to another route (an id that is not an integer, a value with a
// slash) are invalid arguments: a tool only ever calls its own route.
func (t routeTools) Call(ctx context.Context, name string, arguments map[string]any) (mcp.Result, error) {
	route, ok := t.tool(name)
	if !ok {
		return mcp.Result{}, mcp.ErrUnknownTool
	}

	request := t.toRequest(ctx, route, arguments)
	if !t.app.reaches(request, route) {
		return mcp.Result{}, mcp.ErrInvalidArguments
	}

	return t.app.callRoute(request), nil
}

// tool is the route of the tool, if the request may call it.
func (t routeTools) tool(name string) (*Route, bool) {
	route, ok := t.app.toolsByName[name]

	return route, ok && t.allows(route)
}

// reaches tells whether the request matches the route, and no other.
func (a *App) reaches(request *http.Request, route *Route) bool {
	matched, _, _ := a.match(route.Method, request.URL.Path)

	return matched == route
}

// callRoute serves the request in memory, and gives its response as the result of the tool.
func (a *App) callRoute(request *http.Request) mcp.Result {
	response := newResponseBuffer()
	a.routesHandler().ServeHTTP(response, request)

	return response.result()
}

// inputSchema is the JSON schema of the arguments: the path parameters, required, and the fields of the rules.
func (route *Route) inputSchema() map[string]any {
	schema := bodySchema(route.rules)
	properties, _ := schema["properties"].(JSON)
	route.addPageArguments(properties)
	required, _ := schema["required"].([]string)

	if required = slices.Concat(route.addPathArguments(properties), required); len(required) > 0 {
		schema["required"] = required
	}

	return schema
}

// addPageArguments adds ?page= and ?per_page= to the properties of a list.
func (route *Route) addPageArguments(properties JSON) {
	if !route.paginated {
		return
	}

	for name, schema := range pageParameters() {
		properties[name] = schema
	}
}

// addPathArguments adds the path parameters to the properties, and returns their names.
func (route *Route) addPathArguments(properties JSON) []string {
	names := make([]string, len(route.parameters))

	for i, parameter := range route.parameters {
		names[i] = parameter.name
		properties[parameter.name] = JSON{"type": parameter.schemaType()}
	}

	return names
}
