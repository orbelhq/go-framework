package console_test

import (
	"io"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/v2/console"
)

func TestMCPServesTheDevelopmentTools(t *testing.T) {
	emptyFolder(t)

	got := command("mcp").reading(
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"routes"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"serve"}}`,
	).run(t)
	wants := []string{
		`"protocolVersion":"2025-06-18"`,
		`{"name":"routes","description":"List the routes by version, with their rules and handler","inputSchema"`,
		`\"path\":\"/v1/users\"`, `"error":{"code":-32602,"message":"Unknown tool"}`,
	}

	if !slices.EqualFunc(strings.Split(strings.TrimSpace(got.out), "\n"), wants, strings.Contains) {
		t.Errorf("mcp answered:\n%s\nwant one line holding each of %q", got.out, wants)
	}
}

func TestAFailedCheckIsAnErrorOfTheTool(t *testing.T) {
	emptyFolder(t)

	failing := func(*exec.Cmd) (string, int) { return "broken", 1 }
	command("mcp").through(failing).
		reading(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"check"}}`).passes(t, `"isError":true`)
}

func TestAnMCPServerWithoutMessagesPrintsNothing(t *testing.T) {
	emptyFolder(t)
	command("mcp --json").passes(t, "^$")
}

func TestAnMCPLineTooLongIsAnError(t *testing.T) {
	emptyFolder(t)
	command("mcp").reading(strings.Repeat("x", 1<<20+1)).fails(t, 1, "bufio.Scanner: token too long")
}

func TestAnMCPServerThatCannotAnswerExitsWithOne(t *testing.T) {
	emptyFolder(t)

	server := console.New(api, []string{"mcp"}).WithOutputs(closedTerminal{}, io.Discard)
	server.SetInput(strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n"))

	if code := server.Run(t.Context()); code != 1 {
		t.Errorf("mcp = %d, want 1", code)
	}
}
