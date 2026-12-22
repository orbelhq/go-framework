package console

import (
	"bytes"
	"os/exec"
	"slices"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

// usersAPI is an API with GET /v1/users.
func usersAPI(t *testing.T) *orbel.App {
	t.Helper()

	app, err := orbel.New(orbeltest.Config(t))
	if err != nil {
		t.Fatal(err)
	}

	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		orbel.Get(r, "/users", func(*orbel.Request, orbel.None) (any, error) { return nil, nil })
	})

	return app
}

// serveMCP runs orbel mcp on the requests, one per line, for an API with GET /v1/users, and returns its answers.
func serveMCP(t *testing.T, runner Runner, requests ...string) []string {
	t.Helper()

	var out bytes.Buffer

	console := New(usersAPI(t), []string{"mcp"}).WithOutput(&out).WithRunner(runner)
	console.in = strings.NewReader(strings.Join(requests, "\n"))

	if code := console.Run(t.Context()); code != 0 {
		t.Fatalf("mcp = %d %s", code, out.String())
	}

	return strings.Split(strings.TrimSpace(out.String()), "\n")
}

func TestMCPServesTheDevelopmentTools(t *testing.T) {
	answers := serveMCP(t, nil,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"routes"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"serve"}}`,
	)
	wants := []string{
		`"protocolVersion":"2025-06-18"`,
		`{"name":"routes","description":"List the routes by version, with their rules and handler","inputSchema"`,
		`\"path\":\"/v1/users\"`, `"error":{"code":-32602,"message":"Unknown tool"}`,
	}

	if !slices.EqualFunc(answers, wants, strings.Contains) {
		t.Errorf("mcp answered:\n%s\nwant one line holding each of %q", strings.Join(answers, "\n"), wants)
	}
}

func TestAFailedCheckIsAnErrorOfTheTool(t *testing.T) {
	failing := func(*exec.Cmd) (string, int) { return "broken", 1 }
	answers := serveMCP(t, failing, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"check"}}`)

	if !strings.Contains(answers[0], `"isError":true`) {
		t.Errorf("mcp = %s, want the check reported as an error", answers[0])
	}
}

func TestAnMCPServerWithoutMessagesPrintsNothing(t *testing.T) {
	var out bytes.Buffer

	console := New(nil, []string{"mcp", "-json"}).WithOutput(&out)
	console.in = strings.NewReader("")

	if code := console.Run(t.Context()); code != 0 || out.Len() != 0 {
		t.Errorf("mcp -json = %d %q, want nothing", code, out.String())
	}
}

func TestAnMCPLineTooLongIsAnError(t *testing.T) {
	var out bytes.Buffer

	console := New(nil, []string{"mcp", "-json"}).WithOutput(&out)
	console.in = strings.NewReader(strings.Repeat("x", 1<<20+1))

	code := console.Run(t.Context())
	if code != 1 || !strings.Contains(out.String(), `"error":"bufio.Scanner: token too long"`) {
		t.Errorf("mcp = %d %s", code, out.String())
	}
}

func TestAnExitCodeTellsItsStatus(t *testing.T) {
	if got := exitCode(3).Error(); got != "exit status 3" {
		t.Errorf("Error = %q", got)
	}
}
