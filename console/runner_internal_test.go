package console

import (
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestTheRunnersGiveTheExitCodeOfTheProcess(t *testing.T) {
	got := map[string][]any{}

	for name, runner := range map[string]processRunner{"exec": execRunner, "stream": streamRunner} {
		got[name] = exits(t, runner)
	}

	if want := []any{0, 3, 1, true}; !reflect.DeepEqual(got, map[string][]any{"exec": want, "stream": want}) {
		t.Errorf("exit 0, exit 3, a missing command and its message = %v, want %v", got, want)
	}
}

// exits are the exit codes of exit 0, exit 3 and a missing command, and whether the runner tells it is not found.
func exits(t *testing.T, runner processRunner) []any {
	t.Helper()

	_, zero := runner(exec.CommandContext(t.Context(), "sh", "-c", "exit 0"))
	_, three := runner(exec.CommandContext(t.Context(), "sh", "-c", "exit 3"))
	output, missing := runner(exec.CommandContext(t.Context(), "orbel-missing-command"))

	return []any{zero, three, missing, strings.Contains(output, "not found")}
}

func TestTheExecRunnerKeepsBothStreams(t *testing.T) {
	command := exec.CommandContext(t.Context(), "sh", "-c", "echo out; echo err >&2")
	if output, _ := execRunner(command); output != "out\nerr\n" {
		t.Errorf("output = %q, want both streams", output)
	}
}

func TestRenderReportsAStubItCannotFill(t *testing.T) {
	folder := scratchProject(t)
	errs := []error{
		folder.render(domain{Name: "Tag", Package: "tags"}, "missing", "model.go"),
		folder.render(domain{Name: "not a name", Package: "tags"}, "model", "model.go"),
	}

	if slices.Contains(errs, nil) {
		t.Errorf("render of a missing stub, of code that is not Go = %v, want each refused", errs)
	}
}
