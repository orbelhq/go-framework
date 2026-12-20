package orbel_test

import (
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/orbeltest"
)

func tools() (*orbel.App, error) {
	app, err := orbel.New()

	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, app *orbel.App) {
		users := data.NewRepository[User](app.Storage)

		r.Get("/users", func(r *orbel.Request) (any, error) {
			page, err := users.Paginate(r.Context(), r.Page(), r.Input())

			return orbel.Collection(page, resource), err
		}).Summary("List the users").Rules(orbel.Rules{"name": "string"}).MCP()
		r.Get("/users/{id}", func(r *orbel.Request) (any, error) {
			user, err := users.Get(r.Context(), r.ID())

			return resource(user), err
		}).MCP()
		r.Post("/users", func(r *orbel.Request) (any, error) {
			user, err := users.Create(r.Context(), r.Input())

			return resource(user), err
		}).Rules(orbel.Rules{"email": "required|email", "name": "required|string"}).MCP()
	})

	return app, nil
}

func TestTheRoutesAreToolsOfTheMCPEndpoint(t *testing.T) {
	client := orbeltest.New(t, tools)

	client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}).
		AssertOK().
		AssertJSONPath("result.tools.0.name", "get_v1_users").
		AssertJSONPath("result.tools.0.annotations.readOnlyHint", true).
		AssertJSONPath("result.tools.1.inputSchema.required", []string{"id"}).
		AssertJSONPath("result.tools.2.inputSchema.required", []string{"email", "name"})

	created := orbel.JSON{"name": "post_v1_users", "arguments": orbel.JSON{"email": "ada@example.com", "name": "Ada"}}
	client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": created}).
		AssertJSONPath("result.isError", false).
		AssertJSONPath("result.structuredContent.data.id", 1)
	shown := orbel.JSON{"name": "get_v1_users_id", "arguments": orbel.JSON{"id": 1}}
	client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": shown}).
		AssertJSONPath("result.structuredContent.data.name", "Ada")
	listed := orbel.JSON{"name": "get_v1_users", "arguments": orbel.JSON{"name": "Bob"}}
	client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 4, "method": "tools/call", "params": listed}).
		AssertJSONPath("result.structuredContent.meta.total", 0)
	invalid := orbel.JSON{"name": "post_v1_users", "arguments": orbel.JSON{}}
	client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 5, "method": "tools/call", "params": invalid}).
		AssertJSONPath("result.isError", true).
		AssertJSONPath("result.structuredContent.status", 422)
}

func TestTheMCPEndpointSpeaksJSONRPC(t *testing.T) {
	client := orbeltest.New(t, tools)

	client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "method": "notifications/initialized"}).AssertStatus(202)
	client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "ping"}).AssertJSONPath("result", orbel.JSON{})
	client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "initialize"}).
		AssertJSONPath("result.protocolVersion", "2025-11-25").
		AssertJSONPath("result.serverInfo.name", "orbel")
	client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "resources/list"}).
		AssertJSONPath("error.code", -32601).
		AssertJSONPath("error.message", "Method not found: resources/list")
	client.Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": orbel.JSON{"name": "x"}}).
		AssertJSONPath("error.code", -32602)
	client.Post("/mcp", []int{1}).AssertJSONPath("error.code", -32600)
	client.Post("/mcp", orbel.JSON{"method": strings.Repeat("a", 1<<20)}).AssertStatus(413).
		AssertJSONPath("detail", "The request body is larger than 1 MB.")
	client.Get("/mcp").AssertStatus(405).AssertHeader("Allow", "POST").
		AssertJSONPath("detail", "Send MCP messages with POST.")
}

func TestThereIsNoMCPEndpointWithoutTools(t *testing.T) {
	orbeltest.New(t, api).Post("/mcp", orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "ping"}).AssertNotFound()
}
