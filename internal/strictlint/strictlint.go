// Package strictlint checks the rules of AGENTS.md that golangci-lint does not: blocks nested at most one deep,
// range loops and function literals included; constructors with at most two parameters; no vague name; no comment
// that silences a linter; no import against the layers of a domain.
package strictlint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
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
	walk.checkDirectives(file)
	walk.checkLayers(file)
	slices.SortStableFunc(walk.findings, byPosition)

	return walk.findings
}

// CheckDir parses and checks every Go file under root, tests included, in lexical order, with absolute file
// names. testdata and folders whose name starts with a dot are skipped, as the go command does.
func CheckDir(root string) ([]Finding, error) {
	root, err := filepath.Abs(root)

	if err != nil {
		return nil, err
	}

	dir := &dirWalker{files: token.NewFileSet()}
	err = filepath.WalkDir(root, dir.visit)

	return dir.findings, err
}

// dirWalker collects the findings of the files of a folder.
type dirWalker struct {
	files    *token.FileSet
	findings []Finding
}

func (d *dirWalker) visit(path string, entry fs.DirEntry, err error) error {
	if err != nil || skipped(entry) {
		return errorOrSkip(err)
	}

	return d.checkGoFile(path)
}

func (d *dirWalker) checkGoFile(path string) error {
	if !strings.HasSuffix(path, ".go") {
		return nil
	}

	file, err := parser.ParseFile(d.files, path, nil, parser.SkipObjectResolution|parser.ParseComments)

	if err != nil {
		return err
	}

	d.findings = append(d.findings, CheckFile(d.files, file)...)

	return nil
}

// skipped tells whether the entry is a folder that the go command ignores.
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
