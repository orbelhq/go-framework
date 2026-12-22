package orbel_test

import (
	"net/http"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func TestAnAgentThatMayCallNoToolGetsAnEmptyList(t *testing.T) {
	client := orbeltest.New(t, sessionToolOnly)
	list := orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}

	want(t, client.Post("/mcp", list), http.StatusOK, body("result.tools", []any{}))
}

// sessionToolOnly is an API whose only tool requires a session.
func sessionToolOnly(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		orbel.Get(r, "/me", func(*orbel.Request, orbel.None) (orbel.None, error) {
			return orbel.None{}, nil
		}).RequireSession().MCP()
	})

	return app, err
}
