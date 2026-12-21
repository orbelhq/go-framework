package console_test

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/console"
	"github.com/orbelhq/go-framework/orbeltest"
)

func show(*orbel.Request) (any, error) { return nil, nil }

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
		r.Get("/users/{id}", show).Summary("Show a user").Input(query{})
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

	code := console.New(api, args, &out, runner).Run(t.Context())

	return out.String(), code
}

func TestRoutesListsTheRoutes(t *testing.T) {
	out, code := run(t, []string{"routes", "-json"}, nil)

	var result struct {
		Routes []map[string]any `json:"routes"`
	}

	if err := json.Unmarshal([]byte(out), &result); err != nil || code != 0 {
		t.Fatalf("output = %s", out)
	}

	route := result.Routes[0]

	if route["path"] != "/v1/users/{id}" || route["handler"] != "console_test.show" ||
		route["summary"] != "Show a user" {
		t.Errorf("route = %v", route)
	}

	if text, _ := run(t, []string{"routes"}, nil); !strings.Contains(text, "GET     /v1/users/{id}") {
		t.Errorf("table = %s", text)
	}
}

func TestCheckRunsEveryStep(t *testing.T) {
	var ran []string

	runner := func(process *exec.Cmd) (string, int) {
		ran = append(ran, strings.Join(process.Args, " "))

		if process.Args[0] == "gofmt" {
			return "main.go\n", 0
		}

		return "", 0
	}

	out, code := run(t, []string{"check", "-json"}, runner)

	if code != 1 || len(ran) != 4 || !strings.Contains(out, `"passed":false`) {
		t.Errorf("code = %d, ran = %v, output = %s", code, ran, out)
	}

	out, code = run(t, []string{"check"}, func(*exec.Cmd) (string, int) { return "", 0 })

	if code != 0 || !strings.Contains(out, "✓ tests") {
		t.Errorf("code = %d, output = %s", code, out)
	}
}

func TestListAndUnknownCommands(t *testing.T) {
	if out, code := run(t, nil, nil); code != 0 || !strings.Contains(out, "routes") {
		t.Errorf("list = %s", out)
	}

	out, code := run(t, []string{"list", "-json"}, nil)

	if code != 0 || !strings.HasPrefix(out, `{"version":"`) || !strings.Contains(out, `"commands":[{"name":`) {
		t.Errorf("list -json = %s", out)
	}

	if _, code := run(t, []string{"nope"}, nil); code != 2 {
		t.Errorf("code = %d, want 2", code)
	}
}

func TestOpenAPIPrintsOrWritesTheDocument(t *testing.T) {
	out, code := run(t, []string{"openapi"}, nil)

	var document map[string]any

	if err := json.Unmarshal([]byte(out), &document); err != nil || code != 0 || document["openapi"] != "3.1.0" {
		t.Fatalf("output = %s", out)
	}

	t.Chdir(t.TempDir())

	if out, code := run(t, []string{"openapi", "-output=openapi.json", "-json"}, nil); code != 0 ||
		strings.TrimSpace(out) != `{"written":"openapi.json"}` {
		t.Errorf("output = %s, code = %d", out, code)
	}

	if out, code := run(t, []string{"openapi", "-output=openapi.json"}, nil); code != 0 ||
		out != "Written: openapi.json\n" {
		t.Errorf("output = %s, code = %d", out, code)
	}

	for _, outside := range []string{"missing/openapi.json", "../openapi.json"} {
		if out, code := run(t, []string{"openapi", "-output=" + outside}, nil); code != 1 {
			t.Errorf("-output=%s = %s, code = %d, want 1", outside, out, code)
		}
	}
}

func TestCacheClearEmptiesTheCache(t *testing.T) {
	if out, code := run(t, []string{"cache", "clear", "-json"}, nil); code != 0 ||
		strings.TrimSpace(out) != `{"cleared":true}` {
		t.Errorf("output = %s, code = %d", out, code)
	}

	if out, _ := run(t, []string{"cache", "clear"}, nil); strings.TrimSpace(out) != "Cache cleared." {
		t.Errorf("output = %s", out)
	}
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
	out, code := run(t, []string{"openapi", "-h"}, nil)

	if code != 0 || !strings.Contains(out, "-output") || !strings.Contains(out, "-json") {
		t.Errorf("openapi -h = %d %s", code, out)
	}
}

// streams runs the command and returns what it wrote to the output and to the error output.
func streams(t *testing.T, args []string) (stdout, stderr string, code int) {
	t.Helper()

	var out, errs bytes.Buffer

	console := console.New(built(t, app), args, &out, nil)
	console.SetErrors(&errs)
	code = console.Run(t.Context())

	return out.String(), errs.String(), code
}

func TestAnErrorGoesToTheErrorOutput(t *testing.T) {
	t.Chdir(t.TempDir())

	stdout, stderr, code := streams(t, []string{"migrate"})
	if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "no database") {
		t.Errorf("migrate = %d, out %q, errors %q", code, stdout, stderr)
	}

	stdout, stderr, code = streams(t, []string{"nope"})
	if code != 2 || stdout != "" || !strings.Contains(stderr, `unknown command "nope"`) {
		t.Errorf("nope = %d, out %q, errors %q", code, stdout, stderr)
	}

	stdout, stderr, code = streams(t, []string{"openapi", "-nope"})
	if code != 2 || stdout != "" || !strings.Contains(stderr, "flag provided but not defined") {
		t.Errorf("openapi -nope = %d, out %q, errors %q", code, stdout, stderr)
	}
}

func TestWithJSONAnErrorIsAJSONObject(t *testing.T) {
	t.Chdir(t.TempDir())

	for args, want := range map[string]int{"migrate -json": 1, "make migration -json": 2} {
		stdout, stderr, code := streams(t, strings.Fields(args))

		var printed struct {
			Error string `json:"error"`
		}

		if err := json.Unmarshal([]byte(stdout), &printed); err != nil || printed.Error == "" || stderr != "" ||
			code != want {
			t.Errorf("%s = %d, out %q, errors %q, want %d and {\"error\": ...}", args, code, stdout, stderr, want)
		}
	}
}
