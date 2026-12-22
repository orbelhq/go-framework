package strictlint

import (
	"fmt"
	"go/ast"
	"go/token"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

// vagueWords are the words that say nothing of what a name holds or does. A name made with one of them, alone or in
// mixedCaps (userData, ItemList, tmpDir), is refused: name the role instead.
var vagueWords = []string{
	"bar", "baz", "data", "foo", "helper", "helpers", "item", "items", "manager", "managers", "temp", "tmp", "util",
	"utils",
}

// Where words of a mixedCaps name meet: userData, then the end of an acronym, JSONData.
var (
	lowerToUpper   = regexp.MustCompile(`(\p{Ll}|\d)(\p{Lu})`)
	acronymToWord  = regexp.MustCompile(`(\p{Lu}+)(\p{Lu}\p{Ll})`)
	declaredByNode = map[reflect.Type]func(ast.Node) []*ast.Ident{
		reflect.TypeFor[*ast.FuncDecl]():    declares(func(f *ast.FuncDecl) []*ast.Ident { return one(f.Name) }),
		reflect.TypeFor[*ast.TypeSpec]():    declares(func(t *ast.TypeSpec) []*ast.Ident { return one(t.Name) }),
		reflect.TypeFor[*ast.ValueSpec]():   declares(func(v *ast.ValueSpec) []*ast.Ident { return v.Names }),
		reflect.TypeFor[*ast.Field]():       declares(func(f *ast.Field) []*ast.Ident { return f.Names }),
		reflect.TypeFor[*ast.ImportSpec]():  declares(func(i *ast.ImportSpec) []*ast.Ident { return one(i.Name) }),
		reflect.TypeFor[*ast.LabeledStmt](): declares(func(l *ast.LabeledStmt) []*ast.Ident { return one(l.Label) }),
		reflect.TypeFor[*ast.AssignStmt]():  declares(definedByAssign),
		reflect.TypeFor[*ast.RangeStmt]():   declares(definedByRange),
	}
)

func one(name *ast.Ident) []*ast.Ident {
	return []*ast.Ident{name}
}

// declares turns a function of one kind of node into a function of any node of that kind.
func declares[N ast.Node](names func(N) []*ast.Ident) func(ast.Node) []*ast.Ident {
	return func(node ast.Node) []*ast.Ident {
		return names(node.(N))
	}
}

func definedByAssign(assign *ast.AssignStmt) []*ast.Ident {
	if assign.Tok != token.DEFINE {
		return nil
	}

	return identifiers(assign.Lhs)
}

func definedByRange(loop *ast.RangeStmt) []*ast.Ident {
	if loop.Tok != token.DEFINE {
		return nil
	}

	return identifiers([]ast.Expr{loop.Key, loop.Value})
}

// identifiers are the expressions as identifiers, nil for any other expression.
func identifiers(expressions []ast.Expr) []*ast.Ident {
	names := make([]*ast.Ident, 0, len(expressions))

	for _, expression := range expressions {
		name, _ := expression.(*ast.Ident)
		names = append(names, name)
	}

	return names
}

func (w *walker) checkDeclaration(node ast.Node) {
	declared, ok := declaredByNode[reflect.TypeOf(node)]

	if !ok {
		return
	}

	for _, name := range declared(node) {
		w.checkName(name)
	}
}

func (w *walker) checkName(name *ast.Ident) {
	if name == nil {
		return
	}

	word, vague := vagueWord(name.Name)

	if !vague {
		return
	}

	w.report(name, "naming", fmt.Sprintf("%s is vague: %q names no role", name.Name, word))
}

// vagueWord is the first vague word of a name.
func vagueWord(name string) (string, bool) {
	words := wordsOf(name)
	index := slices.IndexFunc(words, func(word string) bool { return slices.Contains(vagueWords, word) })

	if index < 0 {
		return "", false
	}

	return words[index], true
}

// wordsOf splits a name in mixedCaps or snake_case into its words in lowercase: JSONData gives json and data.
func wordsOf(name string) []string {
	split := acronymToWord.ReplaceAllString(name, "${1}_${2}")
	split = lowerToUpper.ReplaceAllString(split, "${1}_${2}")

	return strings.Split(strings.ToLower(split), "_")
}
