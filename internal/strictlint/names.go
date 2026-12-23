package strictlint

import (
	"go/ast"
	"go/token"
	"reflect"
	"slices"
	"strings"
)

// vagueWords are the names that say nothing of what they hold or do, whatever their case. A name made with one of them
// and a word that says the role, such as OrderItem, is allowed.
var vagueWords = []string{
	"bar", "baz", "data", "foo", "helper", "helpers", "item", "items", "manager", "managers", "temp", "tmp", "util",
	"utils",
}

// declaredByNode gives the names that each kind of node declares.
var declaredByNode = map[reflect.Type]func(ast.Node) []*ast.Ident{
	reflect.TypeFor[*ast.FuncDecl]():    declares(func(f *ast.FuncDecl) []*ast.Ident { return one(f.Name) }),
	reflect.TypeFor[*ast.TypeSpec]():    declares(func(t *ast.TypeSpec) []*ast.Ident { return one(t.Name) }),
	reflect.TypeFor[*ast.ValueSpec]():   declares(func(v *ast.ValueSpec) []*ast.Ident { return v.Names }),
	reflect.TypeFor[*ast.Field]():       declares(func(f *ast.Field) []*ast.Ident { return f.Names }),
	reflect.TypeFor[*ast.ImportSpec]():  declares(func(i *ast.ImportSpec) []*ast.Ident { return one(i.Name) }),
	reflect.TypeFor[*ast.LabeledStmt](): declares(func(l *ast.LabeledStmt) []*ast.Ident { return one(l.Label) }),
	reflect.TypeFor[*ast.AssignStmt]():  declares(definedByAssign),
	reflect.TypeFor[*ast.RangeStmt]():   declares(definedByRange),
}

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

// IsVague tells whether the name says nothing of what it holds or does, whatever its case.
func IsVague(name string) bool {
	return slices.Contains(vagueWords, strings.ToLower(name))
}

func (w *walker) checkName(name *ast.Ident) {
	if name != nil && IsVague(name.Name) {
		w.report(name, "naming", name.Name+" is vague: name its role")
	}
}
