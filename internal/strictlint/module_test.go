package strictlint_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/orbelhq/go-framework/v2/internal/strictlint"
)

// moduleRoot is the root of the core.
const moduleRoot = "../.."

func TestEveryFileKeepsTheStrictRules(t *testing.T) {
	for _, finding := range moduleFindings(t) {
		t.Errorf("%s: %s (%s)", finding.Position, finding.Message, finding.Rule)
	}
}

// moduleFindings are the findings of every file of the core, which stop the test when the files cannot be read.
func moduleFindings(t *testing.T) []strictlint.Finding {
	t.Helper()

	root, rootErr := filepath.Abs(moduleRoot)
	findings, checkErr := strictlint.CheckDir(root)

	if err := errors.Join(rootErr, checkErr); err != nil {
		t.Fatal(err)
	}

	return findings
}
