package strictlint

import (
	"errors"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// dirWalker collects the findings of the files under a root folder.
type dirWalker struct {
	root     string
	source   fs.FS
	files    *token.FileSet
	findings []Finding
	// packages tells, by folder of the rooted tree, whether it holds a Go file.
	packages map[string]bool
}

// visit checks a file of the walk, a path of the rooted tree, and skips the folders that the go command ignores below
// the root.
func (d *dirWalker) visit(path string, entry fs.DirEntry, err error) error {
	if err != nil || d.skips(path, entry) {
		return errorOrSkip(err)
	}

	return d.checkFile(path, entry)
}

// skips tells whether the walk leaves out the entry: the root is always walked, whatever its name.
func (d *dirWalker) skips(path string, entry fs.DirEntry) bool {
	return path != "." && skipped(entry)
}

func (d *dirWalker) checkFile(path string, entry fs.DirEntry) error {
	if entry.IsDir() {
		return nil
	}

	return d.checkSource(path, filepath.Join(d.root, filepath.FromSlash(path)))
}

// checkSource checks a file whose name is the absolute name of path: a Go file, or a source in another language that
// the build compiles.
func (d *dirWalker) checkSource(path, name string) error {
	if !slices.Contains(foreignSources, filepath.Ext(path)) {
		return d.checkGoFile(path, name)
	}

	compiled, err := d.inPackage(path)
	if compiled {
		d.findings = append(d.findings, Finding{Position: token.Position{Filename: name}, Rule: "build",
			Message: "the build compiles this file, which no step checks: write its code in Go"})
	}

	return err
}

// inPackage tells whether the folder of the file holds a Go file, which makes it a package that the build compiles
// the file into.
func (d *dirWalker) inPackage(path string) (bool, error) {
	dir := pathpkg.Dir(path)
	if holds, known := d.packages[dir]; known {
		return holds, nil
	}

	entries, err := fs.ReadDir(d.source, dir)
	d.packages[dir] = slices.ContainsFunc(entries, isGoFile)

	return d.packages[dir], err
}

func isGoFile(entry fs.DirEntry) bool {
	return !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go")
}

// foreignSources are the extensions of the files in other languages that the go command compiles into a package.
var foreignSources = []string{".c", ".cc", ".cpp", ".cxx", ".m", ".h", ".hh", ".hpp", ".hxx", ".f", ".F", ".for",
	".f90", ".s", ".S", ".sx", ".swig", ".swigcxx", ".syso"}

func (d *dirWalker) checkGoFile(path, name string) error {
	if filepath.Ext(path) != ".go" {
		return nil
	}

	file, err := d.parse(path, name)
	if err != nil {
		return err
	}

	d.findings = append(d.findings, d.findingsOf(file)...)

	return nil
}

// parse reads the Go file at path, and whether the build of this platform takes it.
func (d *dirWalker) parse(path, name string) (goFile, error) {
	source, readErr := fs.ReadFile(d.source, path)
	syntax, parseErr := parser.ParseFile(d.files, name, source, parser.SkipObjectResolution|parser.ParseComments)
	built, buildErr := everyBuildTakes(filepath.Split(name))

	return goFile{source, syntax, built}, errors.Join(readErr, parseErr, buildErr)
}

// raceBuild is the build of go test -race, which orbel check runs: a file that it leaves out is never tested.
var raceBuild = func() build.Context {
	race := build.Default
	race.BuildTags = append(slices.Clone(race.BuildTags), "race")

	return race
}()

// everyBuildTakes tells whether both the build and the race build of this platform take the file.
func everyBuildTakes(dir, name string) (bool, error) {
	built, err := build.Default.MatchFile(dir, name)
	if err != nil || !built {
		return false, err
	}

	return raceBuild.MatchFile(dir, name)
}

// goFile is a Go file of the walk: its source, its syntax, and whether the builds of this platform take it.
type goFile struct {
	source []byte
	syntax *ast.File
	built  bool
}

// fileRule is a rule that a whole file breaks: one that no linter checks as it is, or at all.
type fileRule struct {
	broken  func(file goFile) bool
	rule    string
	message string
}

// fileRules are the rules of a whole file.
var fileRules = []fileRule{
	{leftOut, "build", "the build of this platform leaves the file out, unchecked: drop its build constraint, or " +
		"the prefix or suffix of its name"},
	{onOlderGo, "build", "a build constraint on a version of Go checks the file as that version of the language: " +
		"drop it"},
	{looksGenerated, "directive", "a linter takes the file for a generated one and skips it: write the line that marks " +
		"generated code before the package clause, or leave it out"},
	{usesC, "build", "code in C, which no step checks: write it in Go"},
}

// findingsOf are the findings of the file, in the order of its source; none for a file that a tool generated.
func (d *dirWalker) findingsOf(file goFile) []Finding {
	if ast.IsGenerated(file.syntax) {
		return nil
	}

	found := slices.Concat(d.fileFindings(file), CheckFile(d.files, file.syntax))
	slices.SortStableFunc(found, byPosition)

	return found
}

// fileFindings are the findings of the rules of a whole file, at its package clause as the file has it.
func (d *dirWalker) fileFindings(file goFile) []Finding {
	at := d.files.PositionFor(file.syntax.Name.Pos(), false)

	var found []Finding

	for _, rule := range fileRules {
		found = append(found, rule.findings(at, file)...)
	}

	return found
}

// findings is the finding of the rule at the position when the file breaks it, none otherwise.
func (r fileRule) findings(at token.Position, file goFile) []Finding {
	if !r.broken(file) {
		return nil
	}

	return []Finding{{Position: at, Rule: r.rule, Message: r.message}}
}

// leftOut tells whether the build of this platform leaves the file out, which go vet, golangci-lint and go test of
// ./... then do not see, while a build with its tags compiles it.
func leftOut(file goFile) bool {
	return !file.built
}

// generatedLine is a line that marks a file as generated, for the linters that read every line of the source.
var generatedLine = regexp.MustCompile(`(?m)^// (Code generated (.* )?DO NOT EDIT\.|Created by cgo - DO NOT EDIT)\r?$`)

// looksGenerated tells whether a linter skips as generated a file that the go command does not take for one: a marking
// line elsewhere in its source, or a first comment that speaks of generated code.
func looksGenerated(file goFile) bool {
	return generatedLine.Match(file.source) || speaksOfGeneratedCode(file.syntax.Comments)
}

// speaksOfGeneratedCode tells whether the first comment of the file says "Code generated" or "DO NOT EDIT".
func speaksOfGeneratedCode(comments []*ast.CommentGroup) bool {
	if len(comments) == 0 {
		return false
	}

	text := comments[0].Text()

	return strings.Contains(text, "Code generated") || strings.Contains(text, "DO NOT EDIT")
}

// onOlderGo tells whether a build constraint of the file sets the version of Go that it is checked with.
func onOlderGo(file goFile) bool {
	return file.syntax.GoVersion != ""
}

// usesC tells whether the file imports "C", whose comment holds code in C that cgo compiles.
func usesC(file goFile) bool {
	return slices.ContainsFunc(file.syntax.Imports, isC)
}

func isC(spec *ast.ImportSpec) bool {
	return spec.Path.Value == `"C"`
}
