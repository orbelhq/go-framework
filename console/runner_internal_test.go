package console

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestTheRunnersGiveTheExitCodeOfTheProcess(t *testing.T) {
	for name, runner := range map[string]processRunner{"exec": execRunner, "stream": streamRunner} {
		t.Run(name, func(t *testing.T) {
			if _, code := runner(exec.CommandContext(t.Context(), "sh", "-c", "exit 0")); code != 0 {
				t.Errorf("exit 0 = %d", code)
			}

			if _, code := runner(exec.CommandContext(t.Context(), "sh", "-c", "exit 3")); code != 3 {
				t.Errorf("exit 3 = %d", code)
			}

			if output, code := runner(exec.CommandContext(t.Context(), "orbel-missing-command")); code != 1 ||
				!strings.Contains(output, "not found") {
				t.Errorf("a missing command = %d %q", code, output)
			}
		})
	}

	output, _ := execRunner(exec.CommandContext(t.Context(), "sh", "-c", "echo out; echo err >&2"))
	if output != "out\nerr\n" {
		t.Errorf("output = %q, want both streams", output)
	}
}

func TestRenderReportsAStubItCannotFill(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = root.Close() })

	folder := project{root: root}

	if err := folder.render(domain{Name: "Tag", Package: "tags"}, "missing", "model.go"); err == nil {
		t.Error("render filled a stub that does not exist")
	}

	if err := folder.render(domain{Name: "not a name", Package: "tags"}, "model", "model.go"); err == nil {
		t.Error("render wrote code that is not Go")
	}
}
