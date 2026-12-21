package console_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/console"
	_ "modernc.org/sqlite"
)

// file writes a file of the project, in a folder it creates.
func file(t *testing.T, name, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRunExitsWithOneWhenTheAPICannotBeBuilt(t *testing.T) {
	failing := func(orbel.Config) (*orbel.App, error) { return nil, errors.New("no routes") }

	if code := console.Run(failing, []string{"about"}); code != 1 {
		t.Errorf("Run = %d, want 1", code)
	}
}

func TestACommandWithoutTheAPIRunsWhenItCannotBeBuilt(t *testing.T) {
	failing := func(orbel.Config) (*orbel.App, error) { return nil, errors.New("no routes") }
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}

	stdout := os.Stdout
	os.Stdout = null

	t.Cleanup(func() { os.Stdout = stdout; _ = null.Close() })

	if code := console.Run(failing, []string{"list"}); code != 0 {
		t.Errorf("Run list = %d, want 0", code)
	}
}

func TestRunExitsWithOneOnAWrongSetting(t *testing.T) {
	t.Setenv("APP_DEBUG", "ture")

	if code := console.Run(app, []string{"about"}); code != 1 {
		t.Errorf("Run = %d, want 1", code)
	}
}

func TestRunRunsTheCommandOnTheTerminal(t *testing.T) {
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}

	stdout := os.Stdout
	os.Stdout = null

	t.Cleanup(func() { os.Stdout = stdout; _ = null.Close() })

	if code := console.Run(app, []string{"list"}); code != 0 {
		t.Errorf("Run list = %d, want 0", code)
	}
}

func TestCheckShowsTheOutputOfAFailedStep(t *testing.T) {
	failing := func(*exec.Cmd) (string, int) { return "vet: broken", 1 }

	if out, code := run(t, []string{"check"}, failing); code != 1 || !strings.Contains(out, "✗ vet\nvet: broken") {
		t.Errorf("check = %d %s", code, out)
	}
}

func TestCacheClearReportsItsError(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "cache")
	file(t, cache, "")
	api := built(t, func(cfg orbel.Config) (*orbel.App, error) {
		cfg.CachePath = cache

		return app(cfg)
	})

	out, code := runOn(t, api, []string{"cache", "clear"}, nil)
	if code != 1 || !strings.Contains(out, "not a directory") {
		t.Errorf("cache clear = %d %s", code, out)
	}
}

func TestServeReportsAnAddressItCannotListenOn(t *testing.T) {
	t.Setenv("HOST", "256.0.0.1")

	if out, code := run(t, []string{"serve"}, nil); code != 1 || out == "" {
		t.Errorf("serve = %d %s", code, out)
	}
}

// failingWriter is a terminal that refuses every write.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed terminal") }

func TestAJSONOutputThatCannotBeWrittenExitsWithOne(t *testing.T) {
	if code := console.New(built(t, app), []string{"routes", "-json"}, failingWriter{}, nil).Run(t.Context()); code != 1 {
		t.Errorf("routes -json = %d, want 1", code)
	}
}

func TestATextOutputThatCannotBeWrittenExitsWithOne(t *testing.T) {
	if code := console.New(built(t, app), []string{"list"}, failingWriter{}, nil).Run(t.Context()); code != 1 {
		t.Errorf("list = %d, want 1", code)
	}
}

func TestACheckThatCannotShowItsResultExitsWithOne(t *testing.T) {
	passing := func(*exec.Cmd) (string, int) { return "", 0 }

	for _, args := range [][]string{{"check"}, {"check", "-json"}} {
		if code := console.New(built(t, app), args, failingWriter{}, passing).Run(t.Context()); code != 1 {
			t.Errorf("%v = %d, want 1", args, code)
		}
	}
}

func TestAnMCPServerThatCannotAnswerExitsWithOne(t *testing.T) {
	server := console.New(built(t, app), []string{"mcp"}, failingWriter{}, nil)
	server.SetInput(strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n"))

	if code := server.Run(t.Context()); code != 1 {
		t.Errorf("mcp = %d, want 1", code)
	}
}

func TestAIInstallReportsATargetItCannotWrite(t *testing.T) {
	t.Chdir(t.TempDir())
	file(t, ".ai/skills/orbel-endpoint/SKILL.md", "# Endpoint\n")
	file(t, ".claude", "")

	if _, code := run(t, []string{"ai", "install"}, nil); code != 1 {
		t.Errorf("ai install over a file = %d, want 1", code)
	}
}

func TestMakeResourceReportsAFolderItCannotMake(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "internal", "")

	if _, code := run(t, []string{"make", "resource", "Tag", "name:string"}, nil); code != 1 {
		t.Errorf("make resource = %d, want 1", code)
	}
}

func TestMakeResourceNeedsTheRoutesOfTheProject(t *testing.T) {
	t.Chdir(t.TempDir())
	file(t, "go.mod", "module app\n")

	if err := os.Mkdir("routes", 0o750); err != nil {
		t.Fatal(err)
	}

	if out, code := run(t, []string{"make", "resource", "Tag", "name:string"}, nil); code != 1 ||
		!strings.Contains(out, "routes/api.go") {
		t.Errorf("make resource without routes/api.go = %d %s", code, out)
	}
}

func TestMakeResourceRefusesRoutesThatAreNotGo(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/v1.go", "package routes\n\nfunc V1(r *orbel.Router, app *orbel.App) {\n\tbroken(\n}\n")

	if out, code := run(t, []string{"make", "resource", "Tag", "name:string"}, nil); code != 1 ||
		!strings.HasPrefix(out, "routes/v1.go:5:1: ") {
		t.Errorf("make resource on broken routes = %d %s", code, out)
	}
}

func TestMakeAPIRefusesARoutesFileThatIsNotGo(t *testing.T) {
	t.Chdir(t.TempDir())
	file(t, "go.mod", "module app\n")
	file(t, "routes/api.go", "package routes\n\nfunc API() {\n\tapp.Version(1, V1)\n\tbroken(\n}\n")
	file(t, "openapi.json", `{"openapi": "3.1.0", "paths": {"/v2/orders": {"post": {"requestBody": {"content": `+
		`{"application/json": {"schema": {"properties": {"email": {"type": "string"}}}}}}}}}}`)

	if out, code := run(t, []string{"make", "api"}, nil); code != 1 || !strings.Contains(out, "routes/api.go:6:1: ") {
		t.Errorf("make api on a broken routes/api.go = %d %s", code, out)
	}
}

func TestACommandNeedsToOpenTheProjectFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root opens a folder without the read permission")
	}

	application := built(t, app)
	dir := filepath.Join(t.TempDir(), "locked")

	// The folder can be entered but not listed, so it cannot be opened; it stays empty, so the test removes it.
	if err := os.Mkdir(dir, 0o300); err != nil {
		t.Fatal(err)
	}

	t.Chdir(dir)

	var out bytes.Buffer

	code := console.New(application, []string{"list"}, &out, nil).Run(t.Context())

	if code != 1 || !strings.Contains(out.String(), "cannot open the folder of the project") {
		t.Errorf("list = %d %s", code, out.String())
	}
}
