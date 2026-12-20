package orbel

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/mcp"
	"github.com/orbelhq/go-framework/problem"
)

// mcpPath is the endpoint that serves the routes marked with MCP() as tools.
const mcpPath = "/mcp"

var notWord = regexp.MustCompile(`[^a-z0-9]+`)

// MCP exposes the route as a tool of POST /mcp, for AI agents: it runs through the same validation, sessions and
// handler as an HTTP request.
func (route *Route) MCP() *Route {
	route.isTool = true

	return route
}

// toolName is get_v1_users_id for GET /v1/users/{id}.
func (route *Route) toolName() string {
	return strings.ToLower(route.Method) + "_" + strings.Trim(notWord.ReplaceAllString(route.Path, "_"), "_")
}

// serveMCP answers POST /mcp when a route is a tool; it tells whether it answered.
func (a *App) serveMCP(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != mcpPath {
		return false
	}

	tools := a.tools(r)

	if len(tools.routes) == 0 {
		return false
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

	content, err := readBody(r)

	if err != nil {
		a.writeError(w, r, err)

		return
	}

	response := mcp.Server{Version: Version, Tools: tools}.Respond(r.Context(), content)

	if response == nil {
		w.WriteHeader(http.StatusAccepted)

		return
	}

	writeJSON(w, r, http.StatusOK, "application/json", response)
}

func (a *App) tools(r *http.Request) routeTools {
	tools := routeTools{app: a, request: r}

	for _, route := range a.routes {
		if route.isTool {
			tools.routes = append(tools.routes, route)
		}
	}

	return tools
}

// routeTools are the routes marked with MCP(), called with the headers of the /mcp request.
type routeTools struct {
	app     *App
	routes  []*Route
	request *http.Request
}

func (t routeTools) List() []mcp.Tool {
	tools := make([]mcp.Tool, len(t.routes))

	for i, route := range t.routes {
		tools[i] = mcp.Tool{
			Name: route.toolName(), Title: route.summary, Description: route.summary,
			InputSchema: route.inputSchema(), Annotations: map[string]any{"readOnlyHint": route.Method == http.MethodGet},
		}
	}

	return tools
}

func (t routeTools) Call(ctx context.Context, name string, arguments map[string]any) (mcp.Result, bool) {
	for _, route := range t.routes {
		if route.toolName() == name {
			recorder := httptest.NewRecorder()
			t.app.route(recorder, t.toRequest(ctx, route, arguments))
			result := mcp.Text(recorder.Body.String(), recorder.Code >= http.StatusBadRequest)

			var data map[string]any

			if json.Unmarshal(recorder.Body.Bytes(), &data) == nil {
				result["structuredContent"] = data
			}

			return result, true
		}
	}

	return nil, false
}

// toRequest is the HTTP request of a tool call: the path parameters in the path, the other arguments in the query
// string of a GET or in the JSON body.
func (t routeTools) toRequest(ctx context.Context, route *Route, arguments map[string]any) *http.Request {
	params, rest := map[string]string{}, map[string]any{}

	for name, value := range arguments {
		if route.hasParameter(name) {
			params[name] = url.PathEscape(toText(value))
		} else {
			rest[name] = value
		}
	}

	target := &url.URL{Path: route.path(params)}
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

	return request
}

func (route *Route) hasParameter(name string) bool {
	return slices.Contains(route.segments, "{"+name+"}")
}

// inputSchema is the JSON schema of the arguments: the path parameters and the fields of the rules.
func (route *Route) inputSchema() map[string]any {
	schema := bodySchema(route.rules)
	properties, _ := schema["properties"].(JSON)
	required, _ := schema["required"].([]string)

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
