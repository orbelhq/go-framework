// Package strictlint checks the rules of AGENTS.md that golangci-lint does not: blocks nested at most two deep, those
// of a function literal included; twenty lines at most, but for a list of routes; three parameters at most, but for a
// constructor of data; no vague name; no comment that silences a linter; no file that the build of the platform leaves
// out; no code in C or assembly; each file of a domain in its role. CheckTables checks who reaches the
// tables, by the types of the code.
package strictlint

import (
	"fmt"
	"go/ast"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Finding is a rule broken at a position of a file.
type Finding struct {
	Position token.Position
	Rule     string
	Message  string
}

// String is the finding as compilers print theirs: file:line:column: message (rule).
func (f Finding) String() string {
	return fmt.Sprintf("%s: %s (%s)", f.Position, f.Message, f.Rule)
}

// CheckFile returns the findings of a parsed file, in the order of the source. Only a file parsed with
// parser.ParseComments holds the comments that silence a linter.
func CheckFile(files *token.FileSet, file *ast.File) []Finding {
	walk := &walker{files: files}
	walk.checkName(file.Name)
	ast.Inspect(file, walk.visit)
	walk.checkLengths(file)
	walk.checkDirectives(file)
	walk.checkRole(file)
	slices.SortStableFunc(walk.findings, byPosition)

	return walk.findings
}

// CheckDir parses and checks every Go file under root, tests included, in lexical order, with absolute file
// names, and refuses the files in other languages that the build compiles. testdata and folders whose name starts
// with a dot are skipped, as the go command does.
func CheckDir(root string) ([]Finding, error) {
	root, err := filepath.Abs(root)

	if err != nil {
		return nil, err
	}

	dir := &dirWalker{root: root, source: os.DirFS(root), files: token.NewFileSet(), packages: map[string]bool{}}
	err = fs.WalkDir(dir.source, ".", dir.visit)

	return dir.findings, err
}

// skipped tells whether the entry is a folder that the go command ignores: testdata, or one whose name starts with a
// dot.
func skipped(entry fs.DirEntry) bool {
	name := entry.Name()

	return entry.IsDir() && (name == "testdata" || strings.HasPrefix(name, "."))
}

// errorOrSkip stops the walk on an error and skips the folder otherwise.
func errorOrSkip(err error) error {
	if err != nil {
		return err
	}

	return fs.SkipDir
}
