package orbel_test

import (
	"net/http"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

var ping = orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "ping"}

func TestTheMCPEndpointOnlyTakesJSONFromItsOwnOrigin(t *testing.T) {
	client := orbeltest.New(t, tools)

	want(t, client.Post("/mcp", ping, "Content-Type", "text/plain"), http.StatusUnsupportedMediaType,
		body("detail", "Send MCP messages as application/json."))
	want(t, client.Post("/mcp", ping, "Origin", "https://evil.example"), http.StatusForbidden,
		body("detail", "MCP messages from another origin are refused."))
	want(t, client.Post("/mcp", ping, "Origin", "null"), http.StatusForbidden)
	want(t, client.Post("/mcp", ping, "Origin", "http://localhost"), http.StatusOK, body("result", orbel.JSON{}))
	want(t, client.Post("/mcp", ping, "Content-Type", "application/json; charset=utf-8"), http.StatusOK)
}

func TestAnOriginOfTheMCPEndpointIsAHostOfTheAPI(t *testing.T) {
	origin := []string{"Host", "api.example.com:8443", "Origin", "https://api.example.com:8443"}

	want(t, orbeltest.New(t, tools).Post("/mcp", ping, origin...), http.StatusForbidden)
	want(t, orbeltest.New(t, hosted(tools)).Post("/mcp", ping, origin...), http.StatusOK)
	want(t, orbeltest.New(t, hosted(tools)).Post("/mcp", ping, "Host", "api.example.com", "Origin", "http://localhost"),
		http.StatusForbidden)
}

// guarded has a tool behind a middleware that refuses its path, one that requires a session and a large one.
func guarded(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	app.Use(adminRefused)
	app.Version(1, guardedRoutes)

	return app, nil
}

// adminRefused is a middleware that answers 403 to every path under /v1/admin.
func adminRefused(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1/admin") {
			w.WriteHeader(http.StatusForbidden)

			return
		}

		next.ServeHTTP(w, r)
	})
}

// guardedRoutes are the routes of guarded.
func guardedRoutes(r *orbel.Router, _ *orbel.App) {
	orbel.Post(r, "/admin/reset", func(*orbel.Request, orbel.None) (any, error) { return "reset", nil }).MCP()
	orbel.Get(r, "/me", func(r *orbel.Request, _ orbel.None) (any, error) {
		var me orbel.JSON

		return me, r.Session().Decode(&me)
	}).RequireSession().MCP()
	orbel.Get(r, "/report", func(*orbel.Request, orbel.None) (any, error) { return strings.Repeat("a", 4096), nil }).MCP()
	orbel.Get(r, "/private", func(*orbel.Request, orbel.None) (any, error) { return "not a tool", nil })
}

func call(name string) orbel.JSON {
	return orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": orbel.JSON{"name": name}}
}

func TestAToolGoesThroughTheMiddlewares(t *testing.T) {
	client := orbeltest.New(t, guarded)

	want(t, client.Post("/v1/admin/reset", nil), http.StatusForbidden)
	want(t, client.Post("/mcp", call("post_v1_admin_reset")), http.StatusOK, body("result.isError", true))
}

func TestAToolResultIsNeverCompressed(t *testing.T) {
	client := orbeltest.New(t, guarded)

	want(t, client.Post("/mcp", call("get_v1_report"), "Accept-Encoding", "identity"), http.StatusOK,
		body("result.structuredContent.data", strings.Repeat("a", 4096)))

	res := client.Post("/mcp", call("get_v1_report"), "Accept-Encoding", "gzip")

	if res.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("the MCP answer of 4 KB is not gzipped: %v", res.Header)
	}
}

func TestAToolThatRequiresASessionIsOnlyListedWithOne(t *testing.T) {
	client := orbeltest.New(t, guarded)
	list := orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}

	want(t, client.Post("/mcp", list), http.StatusOK, body("result.tools.1.name", "get_v1_report"))
	want(t, client.Post("/mcp", call("get_v1_me")), http.StatusOK, body("error.code", -32602))
}

func TestTheToolsOfACacheThatFailsAnswer500(t *testing.T) {
	client := orbeltest.New(t, configured(guarded, cacheInAFile(t)))
	list := orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}

	want(t, client.Post("/mcp", list, "Authorization", "Bearer token"), http.StatusInternalServerError)
	want(t, client.Post("/mcp", list), http.StatusOK, body("result.tools.1.name", "get_v1_report"))
}

func TestMCPHasNoVersionAndTakesASlashAtTheEnd(t *testing.T) {
	client := orbeltest.New(t, tags)

	want(t, client.Post("/mcp", ping, "Accept-Version", "1"), http.StatusOK, body("result", orbel.JSON{}))
	want(t, client.Post("/mcp/", ping), http.StatusOK, body("result", orbel.JSON{}))
	want(t, client.Post("/mcp/", ping, "Accept-Version", "1"), http.StatusOK, body("result", orbel.JSON{}))
}
