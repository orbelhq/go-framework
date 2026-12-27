package console_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/console"
	_ "modernc.org/sqlite"
)

// query is the input of the route of the tests.
type query struct {
	Name string `query:"name"`
}

func show(*orbel.Request, query) (any, error) { return nil, nil }

// api is the API of the tests: GET /v1/users.
func api(app *orbel.App) {
	app.Version(1, orbel.Routes{orbel.Get("/users", show).Summary("List the users")})
	app.Routes(orbel.Routes{orbel.Post("/hooks", show).MCP()})
}

// call is a command line, and the API and the processes it runs with.
type call struct {
	line    string
	declare func(app *orbel.App)
	runner  console.Runner
	input   string
}

// command is a command line on the API of the tests, whose processes pass.
func command(line string) call {
	return call{line: line, declare: api, runner: passing}
}

// on is the command on another API.
func (c call) on(declare func(app *orbel.App)) call {
	c.declare = declare

	return c
}

// through is the command with another runner of its processes.
func (c call) through(runner console.Runner) call {
	c.runner = runner

	return c
}

// reading is the command with lines on its input.
func (c call) reading(lines ...string) call {
	c.input = strings.Join(lines, "\n")

	return c
}

// result is what a command printed and the code it exited with.
type result struct {
	line string
	out  string
	errs string
	code int
}

// run runs the command in the current folder, which is the project.
func (c call) run(t *testing.T) result {
	t.Helper()

	var out, errs bytes.Buffer

	command := console.New(c.declare, strings.Fields(c.line)).WithOutputs(&out, &errs).WithRunner(c.runner)
	command.SetInput(strings.NewReader(c.input))
	code := command.Run(t.Context())

	return result{line: c.line, out: out.String(), errs: errs.String(), code: code}
}

// passes runs the command, which must exit with 0, write no error, and print each text.
func (c call) passes(t *testing.T, texts ...string) {
	t.Helper()

	got := c.run(t)
	if got.code != 0 || got.errs != "" {
		t.Errorf("%s = %d, errors %q, want 0", got.line, got.code, got.errs)
	}

	got.prints(t, texts...)
}

// fails runs the command, which must exit with the code and name each text in its error.
func (c call) fails(t *testing.T, code int, texts ...string) {
	t.Helper()

	got := c.run(t)
	if got.code != code {
		t.Errorf("%s = %d, want %d", got.line, got.code, code)
	}

	got.out = got.errs
	got.prints(t, texts...)
}

// prints fails the test unless the command printed each text.
func (r result) prints(t *testing.T, texts ...string) {
	t.Helper()

	if missing := missingIn(r.out, texts); len(missing) > 0 {
		t.Errorf("%s = %d, printed %q, errors %q, without %q", r.line, r.code, r.out, r.errs, missing)
	}
}

// decode reads the JSON that the command printed.
func (r result) decode(t *testing.T, into any) {
	t.Helper()

	if err := json.Unmarshal([]byte(r.out), into); err != nil {
		t.Fatalf("%s printed %q: %v", r.line, r.out, err)
	}
}

// missingIn are the texts that the content does not hold. A text between ^ and $ is the whole content.
func missingIn(content string, texts []string) []string {
	return slices.DeleteFunc(slices.Clone(texts), func(text string) bool {
		if whole, ok := strings.CutPrefix(text, "^"); ok {
			return content == strings.TrimSuffix(whole, "$")
		}

		return strings.Contains(content, text)
	})
}

// passing runs no process and passes.
func passing(*exec.Cmd) (string, int) {
	return "", 0
}

// emptyFolder makes a new folder the current one.
func emptyFolder(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
}

// appFile is the bootstrap/app.go of a project with this body.
func appFile(body string) string {
	return "// Package bootstrap declares the API.\npackage bootstrap\n\nimport (\n" +
		"\torbel \"github.com/orbelhq/go-framework/v3\"\n\t_ \"modernc.org/sqlite\"\n)\n\n" +
		"// configure adds what the project needs.\nfunc configure(app *orbel.App) {\n" + body + "}\n"
}

// inShop makes a new project the current folder: the module shop, with this body of configure.
func inShop(t *testing.T, body string) {
	t.Helper()
	emptyFolder(t)
	file(t, "go.mod", "module shop // the API\n\ngo 1.26.0\n")
	file(t, "bootstrap/app.go", appFile(body))
}

// file writes a file of the project, in a folder it creates.
func file(t *testing.T, name, content string) {
	t.Helper()

	err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o750), os.WriteFile(name, []byte(content), 0o600))
	if err != nil {
		t.Fatal(err)
	}
}

// read is a file of the project.
func read(t *testing.T, name string) string {
	t.Helper()

	content, err := fs.ReadFile(os.DirFS("."), name)
	if err != nil {
		t.Fatal(err)
	}

	return string(content)
}

// holds fails the test unless the file of the project holds each text.
func holds(t *testing.T, name string, texts ...string) {
	t.Helper()

	content := read(t, name)
	if missing := missingIn(content, texts); len(missing) > 0 {
		t.Errorf("%s has no %q:\n%s", name, missing, content)
	}
}

// rejects runs the command, which must exit with 1 and print each text: its result tells why.
func (c call) rejects(t *testing.T, texts ...string) {
	t.Helper()

	got := c.run(t)
	if got.code != 1 || got.errs != "" {
		t.Errorf("%s = %d, errors %q, want 1 and its result alone", got.line, got.code, got.errs)
	}

	got.prints(t, texts...)
}
