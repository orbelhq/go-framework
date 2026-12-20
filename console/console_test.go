package console_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/console"
)

func show(*orbel.Request) (any, error) { return nil, nil }

func app() *orbel.App {
	app := orbel.New()
	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		r.Get("/users/{id}", show).Summary("Show a user").Rules(orbel.Rules{"name": "string"})
	})

	return app
}

func run(args []string, runner console.Runner) (string, int) {
	var out bytes.Buffer

	code := console.New(app(), args, &out, runner).Run()

	return out.String(), code
}

func TestRoutesListsTheRoutes(t *testing.T) {
	out, code := run([]string{"routes", "--json"}, nil)

	var result struct {
		Routes []map[string]any `json:"routes"`
	}

	if err := json.Unmarshal([]byte(out), &result); err != nil || code != 0 {
		t.Fatalf("output = %s", out)
	}

	route := result.Routes[0]

	if route["path"] != "/v1/users/{id}" || route["handler"] != "console_test.show" || route["summary"] != "Show a user" {
		t.Errorf("route = %v", route)
	}

	if text, _ := run([]string{"routes"}, nil); !strings.Contains(text, "GET     /v1/users/{id}") {
		t.Errorf("table = %s", text)
	}
}

func TestCheckRunsEveryStep(t *testing.T) {
	var ran []string

	runner := func(name string, args ...string) (string, int) {
		ran = append(ran, name+" "+strings.Join(args, " "))

		if name == "gofmt" {
			return "main.go\n", 0
		}

		return "", 0
	}

	out, code := run([]string{"check", "--json"}, runner)

	if code != 1 || len(ran) != 4 || !strings.Contains(out, `"passed":false`) {
		t.Errorf("code = %d, ran = %v, output = %s", code, ran, out)
	}

	out, code = run([]string{"check"}, func(string, ...string) (string, int) { return "", 0 })

	if code != 0 || !strings.Contains(out, "✓ tests") {
		t.Errorf("code = %d, output = %s", code, out)
	}
}

func TestListAndUnknownCommands(t *testing.T) {
	if out, code := run(nil, nil); code != 0 || !strings.Contains(out, "routes") {
		t.Errorf("list = %s", out)
	}

	out, code := run([]string{"list", "--json"}, nil)

	if code != 0 || !strings.HasPrefix(out, `{"commands":[{"description":`) || !strings.Contains(out, `"version":"`) {
		t.Errorf("list --json = %s", out)
	}

	if _, code := run([]string{"nope"}, nil); code != 2 {
		t.Errorf("code = %d, want 2", code)
	}
}

func TestOpenAPIPrintsOrWritesTheDocument(t *testing.T) {
	out, code := run([]string{"openapi"}, nil)

	var document map[string]any

	if err := json.Unmarshal([]byte(out), &document); err != nil || code != 0 || document["openapi"] != "3.1.0" {
		t.Fatalf("output = %s", out)
	}

	file := t.TempDir() + "/openapi.json"

	if out, code := run([]string{"openapi", "--output=" + file, "--json"}, nil); code != 0 ||
		strings.TrimSpace(out) != `{"written":"`+file+`"}` {
		t.Errorf("output = %s, code = %d", out, code)
	}

	if out, code := run([]string{"openapi", "--output=" + t.TempDir() + "/missing/openapi.json"}, nil); code != 1 {
		t.Errorf("output = %s, code = %d, want 1", out, code)
	}
}

func TestCacheClearEmptiesTheCache(t *testing.T) {
	t.Setenv("CACHE_PATH", t.TempDir())

	if out, code := run([]string{"cache:clear", "--json"}, nil); code != 0 || strings.TrimSpace(out) != `{"cleared":true}` {
		t.Errorf("output = %s, code = %d", out, code)
	}

	if out, _ := run([]string{"cache:clear"}, nil); strings.TrimSpace(out) != "Cache cleared." {
		t.Errorf("output = %s", out)
	}
}
