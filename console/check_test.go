package console_test

import (
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// steps runs the steps of orbel check: gofmt lists a file to format, every other step passes. It keeps the command
// line of each step and the input of the lint step.
type steps struct {
	ran   []string
	rules []byte
}

func (s *steps) run(process *exec.Cmd) (string, int) {
	s.ran = append(s.ran, strings.Join(process.Args, " "))

	if process.Stdin != nil {
		s.rules, _ = io.ReadAll(process.Stdin)
	}

	if process.Args[0] == "gofmt" {
		return "main.go\n", 0
	}

	return "", 0
}

// inProject runs the test in an empty module, app.
func inProject(t *testing.T) {
	t.Helper()
	project := filepath.Join(t.TempDir(), "my project")
	file(t, filepath.Join(project, "go.mod"), "module app\n\ngo 1.26.0\n")
	t.Chdir(project)
}

func TestCheckRunsEveryStep(t *testing.T) {
	inProject(t)

	check := &steps{}
	expect(t, []string{"check", "-json"}, check.run, 1, `"passed":false`)
	expect(t, []string{"check"}, passing, 0, "✓ strict", "✓ tests")

	if len(check.ran) != 4 {
		t.Errorf("check ran %v, want 4 steps", check.ran)
	}
}

func TestCheckLintsWithTheRulesOfTheFramework(t *testing.T) {
	rules := read(t, "golangci.yml")
	inProject(t)

	check := &steps{}
	expect(t, []string{"check"}, check.run, 1, "✓ lint", "✓ strict")

	if got := []string{check.ran[2], string(check.rules)}; got[0] != "golangci-lint run --config=/dev/stdin" ||
		got[1] != rules {
		t.Errorf("lint ran %q with %d bytes of rules, want the %d bytes of golangci.yml", got[0], len(got[1]), len(rules))
	}
}

func TestCheckFailsOnABlockNestedTwice(t *testing.T) {
	inProject(t)
	file(t, "nested.go", "package app\n\nfunc first(values []int) int {\n\tfor _, value := range values {\n"+
		"\t\tif value > 0 {\n\t\t\treturn value\n\t\t}\n\t}\n\n\treturn 0\n}\n")
	expect(t, []string{"check"}, passing, 1, "✓ lint", "✗ strict", "nested.go:5:3: block nested 2 deep")
}

func TestCheckFailsOnALinterDirective(t *testing.T) {
	inProject(t)
	file(t, "quiet.go", "package app\n\n//nolint:unused // later\nfunc first() {}\n")
	expect(t, []string{"check"}, passing, 1, "✗ strict", "quiet.go:3:1: a linter directive silences a finding")
}

func TestCheckFailsOnCodeThatIsNotGo(t *testing.T) {
	inProject(t)
	file(t, "broken.go", "package app\n\nfunc (\n")
	expect(t, []string{"check"}, passing, 1, "✗ strict", "broken.go:")
}
