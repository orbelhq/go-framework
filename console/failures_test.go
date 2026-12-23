package console_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/console"
)

// broken is an API whose declaration is wrong.
func broken(app *orbel.App) {
	app.Version(0)
}

func TestACommandReportsAnAPIThatCannotBeBuilt(t *testing.T) {
	emptyFolder(t)
	command("about").on(broken).fails(t, 1, "the version 0 is below 1")
	command("list").on(broken).passes(t)
}

func TestACommandReportsAWrongSetting(t *testing.T) {
	inShop(t, "\tapp.Version(1)\n")
	t.Setenv("APP_DEBUG", "ture")
	command("about").fails(t, 1, "APP_DEBUG")
	command("make resource Tag name:string").fails(t, 1, "APP_DEBUG")
	command("list").passes(t)
}

func TestRunRunsTheCommandOnTheTerminal(t *testing.T) {
	emptyFolder(t)
	silenceStdout(t)

	if code := console.Run(api, []string{"list"}); code != 0 {
		t.Errorf("Run list = %d, want 0", code)
	}
}

// silenceStdout sends the standard output to /dev/null until the end of the test.
func silenceStdout(t *testing.T) {
	t.Helper()

	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}

	stdout := os.Stdout
	os.Stdout = null

	t.Cleanup(func() {
		os.Stdout = stdout
		_ = null.Close()
	})
}

// closedTerminal refuses every write.
type closedTerminal struct{}

func (closedTerminal) Write([]byte) (int, error) { return 0, errors.New("closed terminal") }

func TestAnOutputThatCannotBeWrittenExitsWithOne(t *testing.T) {
	emptyFolder(t)

	for _, args := range [][]string{{"routes", "--json"}, {"list"}, {"check"}, {"check", "--json"}} {
		closed := console.New(api, args).WithOutputs(closedTerminal{}, io.Discard).WithRunner(passing)
		if code := closed.Run(t.Context()); code != 1 {
			t.Errorf("%v = %d, want 1", args, code)
		}
	}
}

func TestACommandNeedsToOpenTheProjectFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root opens a folder without the read permission")
	}

	// The folder can be entered but not listed, so it cannot be opened; it stays empty, so the test removes it.
	locked := filepath.Join(t.TempDir(), "locked")
	if err := os.Mkdir(locked, 0o300); err != nil {
		t.Fatal(err)
	}

	t.Chdir(locked)
	command("list").fails(t, 1, "cannot open the folder of the project")
}
