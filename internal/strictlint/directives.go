package strictlint

import (
	"cmp"
	"go/ast"
	"regexp"
	"slices"
)

// directive matches a comment that silences a linter instead of fixing what it found, written as the linters obey
// it: nolint after // and any spaces or slashes, lint:ignore and lint:file-ignore, revive:disable, gocognit:ignore,
// the nosec marker of gosec anywhere in a comment and its gosec:disable at the start of one, and the line
// directives, which move a finding to a file that is not linted.
var directive = regexp.MustCompile(`^//[/ ]*nolint( |:|$)|^//lint:(file-)?ignore|^//\s*revive:disable|` +
	`^//gocognit:ignore$|#nosec|^//gosec:disable( |$)|^(//|/\*)line `)

// checkDirectives reports each comment of the file that silences a linter.
func (w *walker) checkDirectives(file *ast.File) {
	for _, comment := range directives(file) {
		w.report(comment, "directive", "a linter directive silences a finding: fix its cause instead")
	}
}

// directives are the comments of the file that silence a linter, in the order of the source.
func directives(file *ast.File) []*ast.Comment {
	var found []*ast.Comment

	for _, group := range file.Comments {
		found = append(found, slices.DeleteFunc(slices.Clone(group.List), silencesNothing)...)
	}

	return found
}

func silencesNothing(comment *ast.Comment) bool {
	return !directive.MatchString(comment.Text)
}

// byPosition orders the findings of one file as they appear in its source.
func byPosition(a, b Finding) int {
	return cmp.Compare(a.Position.Offset, b.Position.Offset)
}
