package orbel_test

import (
	"net/http"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/orbeltest"
)

// Filter is the query of the users tool; Signup the body of the tool that creates a user.
type (
	Filter struct {
		Name string `json:"name,omitempty"`
	}
	Signup struct {
		Email string `json:"email" validate:"required,email"`
		Name  string `json:"name" validate:"required"`
	}
)

func tools() (*orbel.App, error) {
	app, err := orbel.New()

	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, app *orbel.App) {
		users := data.NewStore[User](app.Storage)

		r.Get("/users", func(r *orbel.Request) (any, error) {
			page, err := users.Paginate(r.Context(), r.Page(), orbel.Input[Filter](r))

			return data.MapPage(page, newResponse), err
		}).Summary("List the users").Input(Filter{}).MCP()
		r.Get("/users/{id}", func(r *orbel.Request) (any, error) {
			user, err := users.Get(r.Context(), r.ID())

			return newResponse(user), err
		}).MCP()
		r.Post("/users", func(r *orbel.Request) (any, error) {
			user, err := users.Create(r.Context(), orbel.Input[Signup](r))

			return newResponse(user), err
		}).Input(Signup{}).MCP()
	})

	return app, nil
}

func TestTheRoutesAreToolsOfTheMCPEndpoint(t *testing.T) {
	client := orbeltest.New(t, tools)

	want(t, client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}), http.StatusOK, body("result.tools.0.name", "get_v1_users"), body("result.tools.0.annotations.readOnlyHint", true), body("result.tools.1.inputSchema.required", []string{"id"}), body("result.tools.2.inputSchema.required", []string{"email", "name"}))

	created := orbel.JSON{"name": "post_v1_users", "arguments": orbel.JSON{"email": "ada@example.com", "name": "Ada"}}
	want(t, client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": created}), 0, body("result.isError", false), body("result.structuredContent.data.id", 1))
	shown := orbel.JSON{"name": "get_v1_users_id", "arguments": orbel.JSON{"id": 1}}
	want(t, client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": shown}), 0, body("result.structuredContent.data.name", "Ada"))
	listed := orbel.JSON{"name": "get_v1_users", "arguments": orbel.JSON{"name": "Bob"}}
	want(t, client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 4, "method": "tools/call", "params": listed}), 0, body("result.structuredContent.meta.total", 0))
	invalid := orbel.JSON{"name": "post_v1_users", "arguments": orbel.JSON{}}
	want(t, client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 5, "method": "tools/call", "params": invalid}), 0, body("result.isError", true), body("result.structuredContent.status", 422))
}

func TestTheMCPEndpointSpeaksJSONRPC(t *testing.T) {
	client := orbeltest.New(t, tools)

	want(t, client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "method": "notifications/initialized"}), 202)
	want(t, client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "ping"}), 0, body("result", orbel.JSON{}))
	want(t, client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "initialize"}), 0, body("result.protocolVersion", "2025-11-25"), body("result.serverInfo.name", "orbel"))
	want(t, client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "resources/list"}), 0, body("error.code", -32601), body("error.message", "Method not found: resources/list"))
	want(t, client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": orbel.JSON{"name": "x"}}), 0, body("error.code", -32602))
	want(t, client.Post("/mcp", []int{1}), 0, body("error.code", -32600))
	want(t, client.Post("/mcp", orbel.JSON{"method": strings.Repeat("a", 1<<20)}), 413, body("detail", "The request body is larger than 1 MB."))
	want(t, client.Get("/mcp"), 405, header("Allow", "POST"), body("detail", "Send MCP messages with POST."))
}

func TestThereIsNoMCPEndpointWithoutTools(t *testing.T) {
	want(t, orbeltest.New(t, api).Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "ping"}), http.StatusNotFound)
}
