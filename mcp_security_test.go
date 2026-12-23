package orbel_test

import (
	"net/http"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/orbeltest"
)

var ping = orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "ping"}

func TestTheMCPEndpointOnlyTakesJSONFromItsOwnOrigin(t *testing.T) {
	client := orbeltest.New(t, tools)

	want(t, client.Post("/mcp", ping, "Content-Type", "text/plain"), status(http.StatusUnsupportedMediaType),
		body("detail", "Send MCP messages as application/json."))
	want(t, client.Post("/mcp", ping, "Origin", "https://evil.example"), status(http.StatusForbidden),
		body("detail", "MCP messages from another origin are refused."))
	want(t, client.Post("/mcp", ping, "Origin", "null"), status(http.StatusForbidden))
	want(t, client.Post("/mcp", ping, "Origin", "http://localhost"), status(http.StatusOK),
		body("result.resultType", "complete"))
	want(t, client.Post("/mcp", ping, "Content-Type", "application/json; charset=utf-8"), status(http.StatusOK))
}

func TestAnOriginOfTheMCPEndpointIsAHostOfTheAPI(t *testing.T) {
	origin := []string{"Host", "api.example.com:8443", "Origin", "https://api.example.com:8443"}

	want(t, orbeltest.New(t, tools).Post("/mcp", ping, origin...), status(http.StatusForbidden))
	want(t, orbeltest.New(t, tools, hosted).Post("/mcp", ping, origin...), status(http.StatusOK))
	want(t, orbeltest.New(t, tools, hosted).Post("/mcp", ping, "Host", "api.example.com", "Origin", "http://localhost"),
		status(http.StatusForbidden))
}

// guarded has a tool behind a middleware that refuses it, one that requires a session and a large one.
var guarded = serving(
	orbel.Group("/admin").Use(refused).Routes(orbel.Post("/reset", ok).MCP()),
	orbel.Get("/me", ok).RequireSession().MCP(),
	orbel.Get("/report", answering(strings.Repeat("a", 4096))).MCP(),
	orbel.Get("/private", ok),
)

// refused is a middleware that answers 403.
func refused(http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) })
}

func call(name string) orbel.JSON {
	return orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": orbel.JSON{"name": name}}
}

func TestAToolGoesThroughTheMiddlewares(t *testing.T) {
	client := orbeltest.New(t, guarded)

	want(t, client.Post("/v1/admin/reset", nil), status(http.StatusForbidden))
	want(t, client.Post("/mcp", call("post_v1_admin_reset")), status(http.StatusOK), body("result.isError", true))
}

func TestAToolResultIsNeverCompressed(t *testing.T) {
	client := orbeltest.New(t, guarded)

	want(t, client.Post("/mcp", call("get_v1_report"), "Accept-Encoding", "identity"), status(http.StatusOK),
		body("result.structuredContent.data", strings.Repeat("a", 4096)))

	res := client.Post("/mcp", call("get_v1_report"), "Accept-Encoding", "gzip")

	if res.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("the MCP answer of 4 KB is not gzipped: %v", res.Header)
	}
}

func TestAToolThatRequiresASessionIsOnlyListedWithOne(t *testing.T) {
	client := orbeltest.New(t, guarded)
	list := orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}

	want(t, client.Post("/mcp", list), status(http.StatusOK), body("result.tools.0.name", "get_v1_report"))
	want(t, client.Post("/mcp", call("get_v1_me")), status(http.StatusOK), body("error.code", -32602))
}

func TestTheToolsOfACacheThatFailsAnswer500(t *testing.T) {
	client := orbeltest.New(t, guarded, cacheInAFile(t))
	list := orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}

	want(t, client.Post("/mcp", list, "Authorization", "Bearer token"), status(http.StatusInternalServerError))
	want(t, client.Post("/mcp", list), status(http.StatusOK), body("result.tools.0.name", "get_v1_report"))
}

func TestMCPHasNoVersionAndTakesASlashAtTheEnd(t *testing.T) {
	client := orbeltest.New(t, tags)

	want(t, client.Post("/mcp", ping, "Accept-Version", "1"), status(http.StatusOK),
		body("result.resultType", "complete"))
	want(t, client.Post("/mcp/", ping), status(http.StatusOK),
		body("result.resultType", "complete"))
	want(t, client.Post("/mcp/", ping, "Accept-Version", "1"), status(http.StatusOK),
		body("result.resultType", "complete"))
}

func TestAnAgentThatMayCallNoToolGetsAnEmptyList(t *testing.T) {
	client := orbeltest.New(t, serving(orbel.Get("/me", ok).RequireSession().MCP()))

	want(t, client.Post("/mcp", rpc("tools/list", nil)), status(http.StatusOK), body("result.tools", []any{}))
}
