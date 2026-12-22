package strictlint

import (
	"errors"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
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
}

// visit checks a Go file of the walk, and skips the folders that the go command ignores below the root.
func (d *dirWalker) visit(path string, entry fs.DirEntry, err error) error {
	if err != nil || d.skips(path, entry) {
		return errorOrSkip(err)
	}

	return d.checkGoFile(path)
}

// skips tells whether the walk leaves out the entry: the root is always walked, whatever its name.
func (d *dirWalker) skips(path string, entry fs.DirEntry) bool {
	return path != d.root && skipped(entry)
}

func (d *dirWalker) checkGoFile(path string) error {
	if !strings.HasSuffix(path, ".go") {
		return nil
	}

	file, err := d.parse(path)
	if err != nil {
		return err
	}

	d.findings = append(d.findings, d.findingsOf(file)...)

	return nil
}

// parse reads the Go file at path, and whether the build of this platform takes it.
func (d *dirWalker) parse(path string) (goFile, error) {
	source, readErr := fs.ReadFile(d.source, filepath.ToSlash(strings.TrimPrefix(path, d.root+string(filepath.Separator))))
	syntax, parseErr := parser.ParseFile(d.files, path, source, parser.SkipObjectResolution|parser.ParseComments)
	built, buildErr := everyBuildTakes(path)

	return goFile{source, syntax, built}, errors.Join(readErr, parseErr, buildErr)
}

// raceBuild is the build of go test -race, which orbel check runs: a file that it leaves out is never tested.
var raceBuild = func() build.Context {
	race := build.Default
	race.BuildTags = append(slices.Clone(race.BuildTags), "race")

	return race
}()

// everyBuildTakes tells whether both the build and the race build of this platform take the file.
func everyBuildTakes(path string) (bool, error) {
	built, err := build.Default.MatchFile(filepath.Dir(path), filepath.Base(path))
	raced, raceErr := raceBuild.MatchFile(filepath.Dir(path), filepath.Base(path))

	return built && raced, errors.Join(err, raceErr)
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
	{generated, "directive", "a generated file is not linted: generate code that holds the limits, or keep it in a " +
		"module of its own that the project requires"},
}

// findingsOf are the findings of the file, in the order of its source.
func (d *dirWalker) findingsOf(file goFile) []Finding {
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
var generatedLine = regexp.MustCompile(`(?m)^// (Code generated .* DO NOT EDIT\.|Created by cgo - DO NOT EDIT)\r?$`)

// generated tells whether a linter skips the file as generated: a marking line anywhere in its source, or a first
// comment that speaks of generated code.
func generated(file goFile) bool {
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
