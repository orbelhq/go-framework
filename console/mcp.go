package console

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"io"
	"slices"
	"strings"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/internal/mcp"
)

// runMCP answers each line of the input with one line of JSON. A line of more than 1 MiB ends it with an error.
func runMCP(ctx context.Context, c *cli) (result, error) {
	server := mcp.Server{Name: "orbel", Version: orbel.Version, Tools: consoleTools{c}}
	scanner := bufio.NewScanner(c.in)
	scanner.Buffer(nil, 1<<20)

	var err error

	for err == nil && scanner.Scan() {
		err = c.answer(server.Respond(ctx, scanner.Bytes(), nil))
	}

	return nil, cmp.Or(err, scanner.Err())
}

// answer writes the response of a message; a notification has none.
func (c *cli) answer(response *mcp.Response) error {
	if response == nil {
		return nil
	}

	return c.encode(response)
}

// consoleTools runs commands of the console as tools, with --json.
type consoleTools struct {
	console *cli
}

func (t consoleTools) List() []mcp.Tool {
	tools := []mcp.Tool{}

	for _, command := range commands() {
		tools = append(tools, command.asTool()...)
	}

	return tools
}

// asTool is the tool of a command that the agents may run, none for the others.
func (c command) asTool() []mcp.Tool {
	if !c.tool {
		return nil
	}

	return []mcp.Tool{{
		Name: c.name, Description: c.description,
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
	}}
}

func (t consoleTools) Call(ctx context.Context, name string, _ map[string]any) (mcp.Result, error) {
	if !slices.ContainsFunc(commands(), func(command command) bool { return command.tool && command.name == name }) {
		return mcp.Result{}, mcp.ErrUnknownTool
	}

	var out bytes.Buffer

	tool := newCLI(t.console.declare, append(strings.Fields(name), "--json"))
	tool.runner, tool.out, tool.errs = t.console.runner, &out, io.Discard
	code := tool.run(ctx)

	return mcp.Result{Text: strings.TrimSpace(out.String()), IsError: code != 0}, nil
}
