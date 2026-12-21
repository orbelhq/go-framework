package strictlint_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/internal/strictlint"
)

// moduleRoot is the root of the core, which holds strict-pending.txt.
const moduleRoot = "../.."

// pendingFiles are the files of strict-pending.txt, by path from the root of the module.
func pendingFiles(t *testing.T) map[string]bool {
	t.Helper()

	list, err := os.ReadFile(filepath.Join(moduleRoot, "strict-pending.txt"))

	if err != nil {
		t.Fatal(err)
	}

	return parsePending(string(list))
}

// parsePending reads a line per file; a line that starts with # is a comment.
func parsePending(list string) map[string]bool {
	pending := map[string]bool{}

	for line := range strings.Lines(list) {
		pending[strings.TrimSpace(line)] = !strings.HasPrefix(line, "#")
	}

	delete(pending, "")

	return pending
}

// checkModule returns the absolute root of the module and the findings of its files.
func checkModule(t *testing.T) (string, []strictlint.Finding) {
	t.Helper()

	root, err := filepath.Abs(moduleRoot)

	if err != nil {
		t.Fatal(err)
	}

	findings, err := strictlint.CheckDir(root)

	if err != nil {
		t.Fatal(err)
	}

	return root, findings
}

func TestEveryFileKeepsTheStrictRulesOrWaitsInThePendingList(t *testing.T) {
	pending := pendingFiles(t)
	root, findings := checkModule(t)

	for _, finding := range findings {
		reportUnlisted(t, pending, root, finding)
	}
}

func reportUnlisted(t *testing.T, pending map[string]bool, root string, finding strictlint.Finding) {
	t.Helper()

	path := filepath.ToSlash(strings.TrimPrefix(finding.Position.Filename, root+string(filepath.Separator)))

	if !pending[path] {
		t.Errorf("%s: %s (%s)", path, finding.Message, finding.Rule)
	}
}

func TestEveryPendingFileExists(t *testing.T) {
	for path, listed := range pendingFiles(t) {
		reportMissing(t, path, listed)
	}
}

func reportMissing(t *testing.T, path string, listed bool) {
	t.Helper()

	if _, err := os.Stat(filepath.Join(moduleRoot, path)); listed && err != nil {
		t.Errorf("strict-pending.txt lists %s, which does not exist: remove the line", path)
	}
}
