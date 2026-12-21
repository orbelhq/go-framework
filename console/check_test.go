package console_test

import (
	"os/exec"
	"strings"
	"testing"
)

// strictLintConfig is a .golangci.yml that keeps every limit of AGENTS.md.
const strictLintConfig = `version: "2"
linters:
  enable:
    - cyclop
    - dupl
    - funlen
    - lll
  settings:
    cyclop:
      max-complexity: 3
    dupl:
      threshold: 150
    funlen:
      lines: 20
      statements: 8
    lll:
      line-length: 120
issues:
  max-issues-per-linter: 0
  max-same-issues: 0
`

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

// inProject runs the test in an empty project whose .golangci.yml is the one given.
func inProject(t *testing.T, lintConfig string) {
	t.Helper()
	t.Chdir(t.TempDir())
	file(t, ".golangci.yml", lintConfig)
}

func TestCheckRunsEveryStep(t *testing.T) {
	inProject(t, strictLintConfig)

	check := &steps{}
	expect(t, []string{"check", "-json"}, check.run, 1, `"passed":false`)
	expect(t, []string{"check"}, passing, 0, "✓ strict", "✓ tests")

	if len(check.ran) != 4 {
		t.Errorf("check ran %v, want 4 steps", check.ran)
	}
}

func TestCheckFailsOnABlockNestedTwice(t *testing.T) {
	inProject(t, strictLintConfig)
	file(t, "nested.go", "package app\n\nfunc first(values []int) int {\n\tfor _, value := range values {\n"+
		"\t\tif value > 0 {\n\t\t\treturn value\n\t\t}\n\t}\n\n\treturn 0\n}\n")
	expect(t, []string{"check"}, passing, 1, "✓ lint", "✗ strict", "nested.go:5:3: block nested 2 deep")
}

func TestCheckFailsOnALinterDirective(t *testing.T) {
	inProject(t, strictLintConfig)
	file(t, "quiet.go", "package app\n\n//nolint:unused // later\nfunc first() {}\n")
	expect(t, []string{"check"}, passing, 1, "✗ strict", "quiet.go:3:1: a linter directive silences a finding")
}

func TestCheckFailsOnCodeThatIsNotGo(t *testing.T) {
	inProject(t, strictLintConfig)
	file(t, "broken.go", "package app\n\nfunc (\n")
	expect(t, []string{"check"}, passing, 1, "✗ strict", "broken.go:")
}

func TestCheckFailsOnALintConfigurationThatHidesOrLoosens(t *testing.T) {
	loose := strings.Replace(strictLintConfig, "max-complexity: 3", "max-complexity: 10", 1) +
		"  exclusions:\n  disable:\n"
	inProject(t, loose)
	expect(t, []string{"check"}, passing, 1, "✗ strict", ".golangci.yml: exclusions: hides issues",
		".golangci.yml: disable: hides issues",
		`.golangci.yml: the limit "max-complexity: 3" is missing`)
}

func TestCheckFailsWithoutALintConfiguration(t *testing.T) {
	t.Chdir(t.TempDir())
	expect(t, []string{"check"}, passing, 1, "✗ strict", "golangci-lint needs the limits of AGENTS.md")
}
