package console

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"slices"
	"strings"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/internal/mcp"
)

// devTools are the commands that orbel mcp gives to the AI agents that write the project.
var devTools = []string{"routes", "openapi", "check"}

// runMCP answers each line of the input with one line of JSON. A line of more than 1 MiB ends it with an error.
func runMCP(ctx context.Context, c *cli) (result, error) {
	server := mcp.Server{Version: orbel.Version, Tools: consoleTools{c}}
	scanner := bufio.NewScanner(c.in)
	scanner.Buffer(nil, 1<<20)

	for scanner.Scan() {
		response := server.Respond(ctx, scanner.Bytes())
		if response == nil {
			continue
		}

		if err := c.encode(response); err != nil {
			return nil, err
		}
	}

	return nil, scanner.Err()
}

// consoleTools runs commands of the console as tools, with -json.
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

func (t consoleTools) Call(ctx context.Context, name string, _ map[string]any) (mcp.Result, error) {
	if !slices.Contains(devTools, name) {
		return mcp.Result{}, mcp.ErrUnknownTool
	}

	var out bytes.Buffer

	args := append(strings.Fields(name), "-json")
	code := newCLI(t.console.app, args, &out, io.Discard, t.console.runner).Run(ctx)

	return mcp.Text(strings.TrimSpace(out.String()), code != 0), nil
}
