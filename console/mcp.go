package console

import (
	"bufio"
	"bytes"
	"context"
	"slices"
	"strings"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/internal/mcp"
)

// devTools are the commands that orbel mcp gives to the AI agents that write the project.
var devTools = []string{"routes", "openapi", "check"}

func runMCP(ctx context.Context, c *cli) int {
	server := mcp.Server{Version: orbel.Version, Tools: consoleTools{c}}
	scanner := bufio.NewScanner(c.in)
	scanner.Buffer(nil, 1<<20)

	for scanner.Scan() {
		if response := server.Respond(ctx, scanner.Bytes()); response != nil {
			c.print(response)
		}
	}

	return 0
}

// consoleTools runs commands of the console as tools, with --json.
type consoleTools struct {
	console *cli
}

func (t consoleTools) List() []mcp.Tool {
	var tools []mcp.Tool

	for _, command := range commands() {
		if slices.Contains(devTools, command.name) {
			tools = append(tools, mcp.Tool{
				Name: command.name, Description: command.description,
				InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			})
		}
	}

	return tools
}

func (t consoleTools) Call(ctx context.Context, name string, _ map[string]any) (mcp.Result, bool) {
	for _, command := range commands() {
		if command.name == name && slices.Contains(devTools, name) {
			var out bytes.Buffer

			code := command.run(ctx, newCLI(t.console.app, []string{name, "--json"}, &out, t.console.runner))

			return mcp.Text(strings.TrimSpace(out.String()), code != 0), true
		}
	}

	return nil, false
}
