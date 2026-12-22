package strictlint_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// silencing are comments that a linter obeys, one a line from line 3 of a source.
var silencing = []string{
	"//nolint:gocritic // the order of the source decides", "// nolint:all", "//  nolint", "/// nolint:cyclop",
	"//nolint", "// #nosec G404", "//gosec:disable G101", "//gosec:disable", "//gocognit:ignore",
	"//lint:ignore U1000 kept", "//lint:file-ignore U1000",
	"//revive:disable", "// revive:disable:exported", "//line zz.txt:1", "/*line zz.txt:1*/",
	"// nolint is a word of this comment, which golangci-lint obeys",
}

// harmless are comments that silence nothing.
var harmless = []string{
	"//go:build linux", "//go:embed stubs", "//go:generate go run gen.go", "// revive:enable", "/* nolint */",
	"// nolintfoo", "// the lines of the file", "/* revive:disable */", "//linear time", "// gosec:disable is refused",
	"// nolint-free", "// nolint, x", "//\tnolint", "//gocognit:ignored", "//gosec:disabled",
}

// commentsSource is a package whose function holds the comments, one a line from line 3.
func commentsSource(comments []string) string {
	return "package p\n\nfunc f() {\n\t" + strings.Join(comments, "\n\t") + "\n}\n"
}

func TestACommentThatSilencesALinterIsRefused(t *testing.T) {
	var want []string

	for line := range silencing {
		want = append(want, fmt.Sprintf("source.go:%d:2: a linter directive silences a finding: fix its cause instead "+
			"(directive)", line+4))
	}

	if got := findingsOf(t, commentsSource(silencing)); !slices.Equal(got, want) {
		t.Errorf("findings = %q, want %q", got, want)
	}
}

func TestACommentThatSilencesNothingIsKept(t *testing.T) {
	if got := findingsOf(t, commentsSource(harmless)); len(got) != 0 {
		t.Errorf("findings = %q, want none", got)
	}
}
