package strictlint_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/v3/internal/strictlint"
)

const aBlockNestedTwiceIsAllowedSource = `package p

func f(values []int) int {
	for _, value := range values {
		if value > 1 {
			return 1
		} else if value > 0 {
			return 2
		} else {
			return 3
		}
	}

	return 0
}
`

const everyKindOfBlockCountsInTheNestingSource = `package p

func f(values []int, c chan int, v any) {
	for _, value := range values {
		if value > 0 {
			for {
			}
		}
	}
	for {
		switch v.(type) {
		case int:
			select {
			case <-c:
				switch {
				}
			}
		}
	}
	func() {
		for range values {
			if true {
			}
		}
	}()
}
`

const aFunctionTakesThreeParametersAtMostSource = `package p

import "context"

type T struct{}

func New(a, b, c int) T                                 { return T{} }
func NewT(a, b, c, d int) T                             { return T{} }
func list(ctx context.Context, a, b, c int)             {}
func find(ctx context.Context, a int, b string, c, d V) {}
func (T) Show(a, b, c, d int)                           {}

var none = func() {}
var many = func(a, b, c, d int) {}
`

const aVagueNameIsRefusedWhereverItIsDeclaredSource = `package utils

import tmp "os"

type Item struct{ Data string }

var data, count = 1, 2

func helper(manager int) (foo int) {
	temp := 1
	for _, item := range []int{} {
	}
	count = temp
Tmp:
	return
}
`

const aVagueWordBesideARoleIsAllowedSource = `package metadata

import (
	_ "embed"
	"os"
)

var (
	itemize, Database, template = 1, 2, 3
	_, barrier                  = 4, 5
)

type OrderItem struct{ JSONData string }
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

func TestABlockNestedTwiceIsAllowed(t *testing.T) {
	assertFindings(t, aBlockNestedTwiceIsAllowedSource)
}

func TestEveryKindOfBlockCountsInTheNesting(t *testing.T) {
	assertFindings(t, everyKindOfBlockCountsInTheNestingSource,
		"source.go:3:1: f has 22 lines, the limit is 20 (length)",
		"source.go:6:4: block nested 3 deep, the limit is 2 (nesting)",
		"source.go:13:4: block nested 3 deep, the limit is 2 (nesting)",
		"source.go:15:5: block nested 4 deep, the limit is 2 (nesting)",
		"source.go:22:4: block nested 3 deep, the limit is 2 (nesting)",
	)
}

func TestAFunctionTakesThreeParametersAtMost(t *testing.T) {
	assertFindings(t, aFunctionTakesThreeParametersAtMostSource,
		"source.go:8:1: NewT takes 4 parameters, the limit is 3 (parameters)",
		"source.go:10:1: find takes 4 parameters, the limit is 3 (parameters)",
		"source.go:11:1: Show takes 4 parameters, the limit is 3 (parameters)",
		"source.go:14:12: a function literal takes 4 parameters, the limit is 3 (parameters)",
	)
}

func TestAVagueNameIsRefusedWhereverItIsDeclared(t *testing.T) {
	assertFindings(t, aVagueNameIsRefusedWhereverItIsDeclaredSource,
		"source.go:1:9: utils is vague: name its role (naming)",
		"source.go:3:8: tmp is vague: name its role (naming)",
		"source.go:5:6: Item is vague: name its role (naming)",
		"source.go:5:19: Data is vague: name its role (naming)",
		"source.go:7:5: data is vague: name its role (naming)",
		"source.go:9:6: helper is vague: name its role (naming)",
		"source.go:9:13: manager is vague: name its role (naming)",
		"source.go:9:27: foo is vague: name its role (naming)",
		"source.go:10:2: temp is vague: name its role (naming)",
		"source.go:11:9: item is vague: name its role (naming)",
		"source.go:14:1: Tmp is vague: name its role (naming)",
	)
}

func TestAVagueWordBesideARoleIsAllowed(t *testing.T) {
	assertFindings(t, aVagueWordBesideARoleIsAllowedSource)
}

// writeFiles writes files of the package data, by path under the folder.
func writeFiles(t *testing.T, folder string, paths ...string) {
	t.Helper()

	for _, path := range paths {
		writeFile(t, filepath.Join(folder, path), "package data\n")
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

func TestCheckDirSkipsTheFoldersThatGoIgnores(t *testing.T) {
	folder := t.TempDir()
	writeFiles(t, folder, "a.go", "b/b_test.go", "testdata/c.go", ".cache/d.go", "e.txt")
	findings, err := strictlint.CheckDir(folder)
	want := []string{
		filepath.Join(folder, "a.go") + `:1:9: data is vague: name its role (naming)`,
		filepath.Join(folder, "b", "b_test.go") + `:1:9: data is vague: name its role (naming)`,
	}

	if got := format(findings); err != nil || !slices.Equal(got, want) {
		t.Errorf("CheckDir = %q, %v; want %q", got, err, want)
	}
}

func TestCheckDirStopsAtAFileThatDoesNotParse(t *testing.T) {
	folder := t.TempDir()
	writeFile(t, filepath.Join(folder, "a.go"), "package")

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
