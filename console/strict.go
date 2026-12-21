package console

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/internal/strictlint"
)

// lintConfig is the configuration of golangci-lint in the project.
const lintConfig = ".golangci.yml"

// lintLimits are the lines that .golangci.yml keeps: the linters of the limits of AGENTS.md, their limits, and every
// issue listed.
var lintLimits = []string{
	"- cyclop", "- dupl", "- funlen", "- lll", "max-complexity: 3", "threshold: 150", "lines: 20", "statements: 8",
	"line-length: 120", "max-issues-per-linter: 0", "max-same-issues: 0",
}

// lintExclusion is a key of .golangci.yml that hides issues or turns linters off instead of fixing what they find.
var lintExclusion = regexp.MustCompile(`(?m)^\s*(exclusions|exclude[a-z-]*|skip-files|skip-dirs|disable[a-z-]*):`)

// strictFindings checks the project against the rules of AGENTS.md that golangci-lint does not have: blocks nested
// once at most, constructors of 2 parameters at most, no vague name, no linter directive, and a .golangci.yml that
// keeps the limits without exclusion. Each finding is a line; any fails the step.
func strictFindings() (string, int) {
	findings, err := strictlint.CheckDir(".")
	if err != nil {
		return err.Error(), 1
	}

	lines := lintConfigFindings()
	for _, finding := range findings {
		lines = append(lines, finding.String())
	}

	return strings.Join(lines, "\n"), min(len(lines), 1)
}

// lintConfigFindings are the exclusions and the missing limits of the configuration of golangci-lint.
func lintConfigFindings() []string {
	config, err := os.ReadFile(lintConfig)
	if err != nil {
		return []string{err.Error() + ": golangci-lint needs the limits of AGENTS.md"}
	}

	return slices.Concat(exclusions(string(config)), missingLimits(string(config)))
}

// exclusions are the keys of the configuration that hide issues.
func exclusions(config string) []string {
	var found []string

	for _, key := range lintExclusion.FindAllString(config, -1) {
		found = append(found, fmt.Sprintf("%s: %s hides issues: fix them instead", lintConfig, strings.TrimSpace(key)))
	}

	return found
}

// missingLimits are the limits of AGENTS.md that the configuration does not set, each on a line of its own.
func missingLimits(config string) []string {
	var found []string

	for _, limit := range slices.DeleteFunc(slices.Clone(lintLimits), setIn(config)) {
		found = append(found, fmt.Sprintf("%s: the limit %q is missing", lintConfig, limit))
	}

	return found
}

// setIn tells whether a limit is a line of the configuration.
func setIn(config string) func(limit string) bool {
	return func(limit string) bool {
		return regexp.MustCompile(`(?m)^\s+` + regexp.QuoteMeta(limit) + `\s*$`).MatchString(config)
	}
}
