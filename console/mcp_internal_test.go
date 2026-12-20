package console

import (
	"bytes"
	"context"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
)

func TestMCPServesTheDevelopmentTools(t *testing.T) {
	var out bytes.Buffer

	app, err := orbel.New()

	if err != nil {
		t.Fatal(err)
	}

	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		r.Get("/users", func(*orbel.Request) (any, error) { return nil, nil })
	})
	console := New(app, []string{"mcp"}, &out, nil)
	console.in = strings.NewReader(strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"routes"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"serve"}}`,
	}, "\n"))

	if code := console.Run(t.Context()); code != 0 {
		t.Fatalf("mcp = %d", code)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")

	for i, want := range []string{
		`"protocolVersion":"2025-06-18"`,
		`{"name":"routes","description":"List the routes by version, with their rules and handler","inputSchema"`,
		`\"path\":\"/v1/users\"`,
		`"error":{"code":-32602,"message":"Unknown tool"}`,
	} {
		if len(lines) != 4 || !strings.Contains(lines[i], want) {
			t.Errorf("line %d has no %s:\n%s", i, want, out.String())
		}
	}
}

func TestAFailedCheckIsAnErrorOfTheTool(t *testing.T) {
	var out bytes.Buffer

	app, err := orbel.New()

	if err != nil {
		t.Fatal(err)
	}

	failing := func(context.Context, string, ...string) (string, int) { return "broken", 1 }
	console := New(app, []string{"mcp"}, &out, failing)
	console.in = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"check"}}`)

	if code := console.Run(t.Context()); code != 0 || !strings.Contains(out.String(), `"isError":true`) {
		t.Errorf("mcp = %d %s, want the check reported as an error", code, out.String())
	}
}
