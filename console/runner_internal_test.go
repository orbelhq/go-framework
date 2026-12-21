package console

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTheRunnersGiveTheExitCodeOfTheProcess(t *testing.T) {
	for name, runner := range map[string]processRunner{"exec": execRunner, "stream": streamRunner} {
		t.Run(name, func(t *testing.T) {
			if _, code := runner(t.Context(), "sh", "-c", "exit 0"); code != 0 {
				t.Errorf("exit 0 = %d", code)
			}

			if _, code := runner(t.Context(), "sh", "-c", "exit 3"); code != 3 {
				t.Errorf("exit 3 = %d", code)
			}

			if output, code := runner(t.Context(), "orbel-missing-command"); code != 1 || !strings.Contains(output, "not found") {
				t.Errorf("a missing command = %d %q", code, output)
			}
		})
	}

	if output, _ := execRunner(t.Context(), "sh", "-c", "echo out; echo err >&2"); output != "out\nerr\n" {
		t.Errorf("output = %q, want both streams", output)
	}
}

func TestRenderReportsAStubItCannotFill(t *testing.T) {
	path := filepath.Join(t.TempDir(), "model.go")

	if err := (domain{Name: "Tag", Package: "tags"}).render("missing", path); err == nil {
		t.Error("render filled a stub that does not exist")
	}

	if err := (domain{Name: "not a name", Package: "tags"}).render("model", path); err == nil {
		t.Error("render wrote code that is not Go")
	}
}
