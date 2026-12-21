package strictlint_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/internal/strictlint"
)

const aBlockNestedOnceIsAllowedSource = `package p

func f(values []int) int {
	for _, value := range values {
		_ = value
	}

	if len(values) > 1 {
		return 1
	} else if len(values) > 0 {
		return 2
	} else {
		return 3
	}
}
`

const everyKindOfBlockCountsInTheNestingSource = `package p

func f(values []int, c chan int, v any) {
	for _, value := range values {
		if value > 0 {
		}
	}
	for {
		switch {
		}
	}
	switch v.(type) {
	case int:
		select {
		case <-c:
			for range values {
			}
		}
	}
}
`

const aFunctionLiteralKeepsTheDepthOfItsBlockSource = `package p

func f(values []int) {
	for range values {
		go func() {
			if true {
			}
		}()
	}
}
`

const aConstructorTakesTwoParametersAtMostSource = `package p

type T struct{}

func New(a, b int) T                    { return T{} }
func NewT(a, b, c int) T                { return T{} }
func Newf(code int, f string, a ...any) {}
func newT[V any](a int, b string, c V)  {}
func (T) NewT(a, b, c int)              {}
func Newline(a, b, c int)               {}
`

const aVagueNameIsRefusedWhereverItIsDeclaredSource = `package utils

import tmp "os"

type ItemList struct{ JSONData string }

var userData, count = 1, 2

func helper(manager int) (foo int) {
	temp := 1
	for _, item := range []int{} {
	}
	count = temp
Tmp:
	return
}
`

const namesThatHoldAVagueWordInsideAWordAreAllowedSource = `package metadata

import (
	_ "embed"
	"os"
)

var (
	itemize, Database, template = 1, 2, 3
	_, barrier                  = 4, 5
)
`

const aCommentThatSilencesALinterIsRefusedSource = `package p

//nolint:gocritic // the order of the source decides
func f() {
	_ = 1 // #nosec G404
	// nolint is a word of this comment, not a directive.
	//lint:ignore U1000 kept
	/* revive:disable */
	// revive:disable:exported
}
`

// findingsOf checks a source and returns its findings as file:line:column: message (rule).
func findingsOf(t *testing.T, source string) []string {
	t.Helper()

	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "source.go", source, parser.SkipObjectResolution|parser.ParseComments)

	if err != nil {
		t.Fatal(err)
	}

	return format(strictlint.CheckFile(files, file))
}

func format(findings []strictlint.Finding) []string {
	lines := make([]string, 0, len(findings))

	for _, finding := range findings {
		lines = append(lines, finding.String())
	}

	return lines
}

func assertFindings(t *testing.T, source string, want ...string) {
	t.Helper()

	if got := findingsOf(t, source); !slices.Equal(got, want) {
		t.Errorf("findings = %q, want %q", got, want)
	}
}

func TestABlockNestedOnceIsAllowed(t *testing.T) {
	assertFindings(t, aBlockNestedOnceIsAllowedSource)
}

func TestEveryKindOfBlockCountsInTheNesting(t *testing.T) {
	assertFindings(t, everyKindOfBlockCountsInTheNestingSource,
		"source.go:5:3: block nested 2 deep, the limit is 1 (nesting)",
		"source.go:9:3: block nested 2 deep, the limit is 1 (nesting)",
		"source.go:14:3: block nested 2 deep, the limit is 1 (nesting)",
		"source.go:16:4: block nested 3 deep, the limit is 1 (nesting)",
	)
}

func TestAFunctionLiteralKeepsTheDepthOfItsBlock(t *testing.T) {
	assertFindings(t, aFunctionLiteralKeepsTheDepthOfItsBlockSource,
		"source.go:6:4: block nested 2 deep, the limit is 1 (nesting)",
	)
}

func TestAConstructorTakesTwoParametersAtMost(t *testing.T) {
	assertFindings(t, aConstructorTakesTwoParametersAtMostSource,
		"source.go:6:6: constructor NewT takes 3 parameters, the limit is 2 (constructor)",
		"source.go:7:6: constructor Newf takes 3 parameters, the limit is 2 (constructor)",
		"source.go:8:6: constructor newT takes 3 parameters, the limit is 2 (constructor)",
	)
}

func TestAVagueNameIsRefusedWhereverItIsDeclared(t *testing.T) {
	assertFindings(t, aVagueNameIsRefusedWhereverItIsDeclaredSource,
		"source.go:1:9: utils is vague: \"utils\" names no role (naming)",
		"source.go:3:8: tmp is vague: \"tmp\" names no role (naming)",
		"source.go:5:6: ItemList is vague: \"item\" names no role (naming)",
		"source.go:5:23: JSONData is vague: \"data\" names no role (naming)",
		"source.go:7:5: userData is vague: \"data\" names no role (naming)",
		"source.go:9:6: helper is vague: \"helper\" names no role (naming)",
		"source.go:9:13: manager is vague: \"manager\" names no role (naming)",
		"source.go:9:27: foo is vague: \"foo\" names no role (naming)",
		"source.go:10:2: temp is vague: \"temp\" names no role (naming)",
		"source.go:11:9: item is vague: \"item\" names no role (naming)",
		"source.go:14:1: Tmp is vague: \"tmp\" names no role (naming)",
	)
}

func TestNamesThatHoldAVagueWordInsideAWordAreAllowed(t *testing.T) {
	assertFindings(t, namesThatHoldAVagueWordInsideAWordAreAllowedSource)
}

// writeFiles writes the files, by path under the folder, with the same source.
func writeFiles(t *testing.T, folder, source string, paths ...string) {
	t.Helper()

	for _, path := range paths {
		writeFile(t, filepath.Join(folder, path), source)
	}
}

func writeFile(t *testing.T, path, source string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestACommentThatSilencesALinterIsRefused(t *testing.T) {
	refused := "a linter directive silences a finding: fix its cause instead (directive)"
	assertFindings(t, aCommentThatSilencesALinterIsRefusedSource,
		"source.go:3:1: "+refused, "source.go:5:8: "+refused, "source.go:7:2: "+refused, "source.go:9:2: "+refused)
}

func TestCheckDirSkipsTheFoldersThatGoIgnores(t *testing.T) {
	folder := t.TempDir()
	writeFiles(t, folder, "package data\n", "a.go", "b/b_test.go", "testdata/c.go", ".cache/d.go", "e.txt")
	findings, err := strictlint.CheckDir(folder)
	want := []string{
		filepath.Join(folder, "a.go") + `:1:9: data is vague: "data" names no role (naming)`,
		filepath.Join(folder, "b", "b_test.go") + `:1:9: data is vague: "data" names no role (naming)`,
	}

	if got := format(findings); err != nil || !slices.Equal(got, want) {
		t.Errorf("CheckDir = %q, %v; want %q", got, err, want)
	}
}

func TestCheckDirStopsAtAFileThatDoesNotParse(t *testing.T) {
	folder := t.TempDir()
	writeFiles(t, folder, "package", "a.go")

	if _, err := strictlint.CheckDir(folder); err == nil {
		t.Error("CheckDir of a broken file: no error")
	}
}

func TestCheckDirStopsAtAMissingFolder(t *testing.T) {
	if _, err := strictlint.CheckDir(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("CheckDir of a missing folder: no error")
	}
}

func TestCheckDirNeedsTheWorkingFolderForARelativePath(t *testing.T) {
	folder := t.TempDir()
	t.Chdir(folder)

	if err := os.Remove(folder); err != nil {
		t.Fatal(err)
	}

	if _, err := strictlint.CheckDir("."); err == nil {
		t.Error("CheckDir without a working folder: no error")
	}
}
