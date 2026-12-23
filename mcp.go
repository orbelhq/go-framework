package orbel

import (
	"context"
	"errors"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/v3/internal/mcp"
	"github.com/orbelhq/go-framework/v3/problem"
)

// mcpPath is the endpoint that serves the routes marked with MCP() as tools.
const mcpPath = "/mcp"

// addTool keeps a route marked with MCP() under the name of its tool.
func (a *App) addTool(route *mountedRoute) {
	if !route.isTool {
		return
	}

	if name := route.sharedArgument(); name != "" {
		a.refuse("%s: a tool has one argument %q, which two parts of its input name", route, name)
	}

	name := route.operationName()
	if taken := a.tools[name]; taken != nil {
		a.refuse("%s: the tool %s is already %s", route, name, taken)
	}

	a.tools[name] = route
}

// sharedArgument is the first name that two parts of the input give, the path, the query or the body; empty for none.
func (route *mountedRoute) sharedArgument() string {
	names := route.queryNames()

	for _, parameter := range parametersOf(route.segments) {
		names = append(names, parameter.name)
	}

	for _, field := range route.input.body.rules {
		names = append(names, field.Name)
	}

	slices.Sort(names)

	for i, name := range names[min(1, len(names)):] {
		if names[i] == name {
			return name
		}
	}

	return ""
}

// servesMCP tells whether the path is /mcp and a route is a tool.
func (a *App) servesMCP(path string) bool {
	return path == mcpPath && len(a.tools) > 0
}

// serveMCP answers a JSON-RPC message of POST /mcp; a notification gets 202 and no body.
func (a *App) serveMCP(w http.ResponseWriter, r *http.Request) {
	tools, err := a.toolsFor(r)
	if err == nil {
		err = a.answerMCP(w, r, tools)
	}

	if err != nil {
		a.writeError(w, r, err)
	}
}

// answerMCP reads the message and writes its answer.
func (a *App) answerMCP(w http.ResponseWriter, r *http.Request, tools routeTools) error {
	if err := a.checkSender(r); err != nil {
		return err
	}

	content, err := readLimited(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		return err
	}

	response := mcp.Server{Name: a.config.Name, Version: a.config.Version, Tools: tools}.
		Respond(r.Context(), content, r.Header)
	if response == nil {
		w.WriteHeader(http.StatusAccepted)

		return nil
	}

	a.write(w, r, document{status: response.Status, media: "application/json", value: response})

	return nil
}

// checkSender refuses a message that is not posted as application/json, which a page of another site cannot send
// without a CORS preflight, or that comes from another origin than the API itself: a browser tab of another site,
// or of a DNS name rebound to a local API, never calls a tool.
func (a *App) checkSender(r *http.Request) error {
	if r.Method != http.MethodPost {
		return problem.New(http.StatusMethodNotAllowed, "Send MCP messages with POST.").
			WithHeader("Allow", http.MethodPost)
	}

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
func (t routeTools) allows(route *mountedRoute) bool {
	return t.signedIn || !route.guards.requiresSession
}

// List is the tools that the request may call, by name: an empty list when it may call none.
func (t routeTools) List() []mcp.Tool {
	tools := []mcp.Tool{}

	for _, name := range slices.Sorted(maps.Keys(t.app.tools)) {
		if route, isAllowed := t.tool(name); isAllowed {
			tools = append(tools, route.tool(name))
		}
	}

	return tools
}

// tool describes the route to the agent.
func (route *mountedRoute) tool(name string) mcp.Tool {
	reads := route.Method == http.MethodGet

	return mcp.Tool{
		Name: name, Title: route.summary, Description: route.summary, InputSchema: route.argumentsSchema(),
		Annotations: map[string]any{"readOnlyHint": reads, "destructiveHint": !reads},
	}
}

// tool is the route of the tool, if the request may call it.
func (t routeTools) tool(name string) (*mountedRoute, bool) {
	route, isTool := t.app.tools[name]

	return route, isTool && t.allows(route)
}

// Call runs the tool as the HTTP request of its path, through the middlewares of the route and of its groups: those of
// the application already ran around the message. A path argument that is missing, empty or that leads to another route
// (an id that is not an integer, a value with a slash) is a mistake that the agent reads: a tool only calls its own
// route.
func (t routeTools) Call(ctx context.Context, name string, arguments map[string]any) (mcp.Result, error) {
	route, isAllowed := t.tool(name)
	if !isAllowed {
		return mcp.Result{}, mcp.ErrUnknownTool
	}

	request := t.requestOf(ctx, route, arguments)

	parts, isPath := splitPath(request.URL.EscapedPath())
	if end := t.app.server.tree.find(parts); !isPath || end == nil || end.route(route.Method) != route {
		return mcp.Result{Text: "Send a valid value for each parameter of the path.", IsError: true}, nil
	}

	response := &responseBuffer{header: http.Header{}, status: http.StatusOK}
	route.serve(response, request)

	return response.result(), nil
}

// argumentsSchema is the JSON Schema of what the route takes, the arguments of its tool: the parameters of the path,
// required, the query and the body.
func (route *mountedRoute) argumentsSchema() map[string]any {
	schema := slices.Concat(route.input.query.rules, route.input.body.rules).Schema()
	properties, _ := schema["properties"].(map[string]any)
	required, _ := schema["required"].([]string)

	for _, parameter := range slices.Concat(route.pathParameters(), route.queryParameters()) {
		name, _ := parameter["name"].(string)
		properties[name] = parameter["schema"]

		if parameter["in"] == "path" {
			required = append(required, name)
		}
	}

	if len(required) > 0 {
		schema["required"] = required
	}

	return schema
}
