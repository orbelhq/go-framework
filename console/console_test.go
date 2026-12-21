package console_test

import (
	"bytes"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/console"
	"github.com/orbelhq/go-framework/orbeltest"
)

func show(*orbel.Request, query) (any, error) { return nil, nil }

// query is the input of the route of the tests.
type query struct {
	Name string `json:"name"`
}

func app(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		orbel.Get(r, "/users/{id}", show).Summary("Show a user")
	})

	return app, nil
}

func run(t *testing.T, args []string, runner console.Runner) (string, int) {
	t.Helper()

	return runOn(t, built(t, app), args, runner)
}

// runOn runs the command on the API.
func runOn(t *testing.T, api *orbel.App, args []string, runner console.Runner) (string, int) {
	t.Helper()

	var out bytes.Buffer

	code := console.New(api, args).WithOutput(&out).WithRunner(runner).Run(t.Context())

	return out.String(), code
}

func TestRoutesListsTheRoutes(t *testing.T) {
	out, code := run(t, []string{"routes", "-json"}, nil)

	var result struct {
		Routes []map[string]any `json:"routes"`
	}

	decode(t, out, &result)

	route := result.Routes[0]
	if got := []any{code, route["path"], route["handler"], route["summary"]}; !reflect.DeepEqual(got,
		[]any{0, "/v1/users/{id}", "console_test.show", "Show a user"}) {
		t.Errorf("code, path, handler, summary = %v", got)
	}

	expect(t, []string{"routes"}, nil, 0, "GET     /v1/users/{id}")
}

// steps runs the steps of orbel check: gofmt lists a file to format, every other step passes.
type steps struct {
	ran []string
}

func (s *steps) run(process *exec.Cmd) (string, int) {
	s.ran = append(s.ran, strings.Join(process.Args, " "))

	if process.Args[0] == "gofmt" {
		return "main.go\n", 0
	}

	return "", 0
}

func TestCheckRunsEveryStep(t *testing.T) {
	check := &steps{}
	expect(t, []string{"check", "-json"}, check.run, 1, `"passed":false`)
	expect(t, []string{"check"}, passing, 0, "✓ tests")

	if len(check.ran) != 4 {
		t.Errorf("check ran %v, want 4 steps", check.ran)
	}
}

func TestCheckFailsOnABlockNestedTwice(t *testing.T) {
	t.Chdir(t.TempDir())
	file(t, "nested.go", "package app\n\nfunc first(values []int) int {\n\tfor _, value := range values {\n"+
		"\t\tif value > 0 {\n\t\t\treturn value\n\t\t}\n\t}\n\n\treturn 0\n}\n")
	expect(t, []string{"check"}, passing, 1, "✓ lint", "✗ strict", "nested.go:5:3: block nested 2 deep")
}

func TestCheckFailsOnCodeThatIsNotGo(t *testing.T) {
	t.Chdir(t.TempDir())
	file(t, "broken.go", "package app\n\nfunc (\n")
	expect(t, []string{"check"}, passing, 1, "✗ strict", "broken.go:")
}

func TestListAndUnknownCommands(t *testing.T) {
	expect(t, nil, nil, 0, "routes")
	expect(t, []string{"list", "-json"}, nil, 0, `^{"version":"`, `"commands":[{"name":`)
	expect(t, []string{"nope"}, nil, 2)
}

func TestOpenAPIPrintsTheDocument(t *testing.T) {
	out, code := run(t, []string{"openapi"}, nil)

	var document map[string]any

	decode(t, out, &document)

	if code != 0 || document["openapi"] != "3.1.0" {
		t.Errorf("openapi = %d %s", code, out)
	}
}

func TestOpenAPIWritesTheDocument(t *testing.T) {
	t.Chdir(t.TempDir())
	expectOutput(t, []string{"openapi", "-output=openapi.json", "-json"}, 0, `{"written":"openapi.json"}`+"\n")
	expectOutput(t, []string{"openapi", "-output=openapi.json"}, 0, "Written: openapi.json\n")
	expect(t, []string{"openapi", "-output=missing/openapi.json"}, nil, 1)
	expect(t, []string{"openapi", "-output=../openapi.json"}, nil, 1)
}

func TestCacheClearEmptiesTheCache(t *testing.T) {
	expectOutput(t, []string{"cache", "clear", "-json"}, 0, `{"cleared":true}`+"\n")
	expectOutput(t, []string{"cache", "clear"}, 0, "Cache cleared.\n")
}

// built is the API of a builder, for a test, which stops on an error.
func built(tb testing.TB, build func(cfg orbel.Config) (*orbel.App, error)) *orbel.App {
	tb.Helper()

	app, err := build(orbeltest.Config(tb))
	if err != nil {
		tb.Fatal(err)
	}

	return app
}

func TestACommandShowsItsFlagsWithH(t *testing.T) {
	expect(t, []string{"openapi", "-h"}, nil, 0, "-output", "-json")
}

// streams runs the command and returns what it wrote to the output and to the error output.
func streams(t *testing.T, args []string) (stdout, stderr string, code int) {
	t.Helper()

	var out, errs bytes.Buffer

	console := console.New(built(t, app), args).WithOutput(&out)
	console.SetErrors(&errs)
	code = console.Run(t.Context())

	return out.String(), errs.String(), code
}

func TestAnErrorGoesToTheErrorOutput(t *testing.T) {
	t.Chdir(t.TempDir())
	expectError(t, []string{"migrate"}, 1, "^no database")
	expectError(t, []string{"nope"}, 2, `unknown command "nope"`)
	expectError(t, []string{"openapi", "-nope"}, 2, "flag provided but not defined")
}

func TestWithJSONAnErrorIsAJSONObject(t *testing.T) {
	t.Chdir(t.TempDir())
	expectJSONError(t, "migrate -json", 1)
	expectJSONError(t, "make migration -json", 2)
}
