package strictlint

import (
	"fmt"
	"go/ast"
	"go/types"
	"slices"
)

// checkParameters reports a function, a method or a function literal that takes too many parameters.
func (w *walker) checkParameters(node ast.Node) {
	name, kind := signatureOf(node)
	if kind == nil {
		return
	}

	if taken := parametersOf(kind); taken > maxParameters && !carriesData(node) {
		w.report(node, "parameters", fmt.Sprintf("%s takes %d parameters, the limit is %d", name, taken, maxParameters))
	}
}

// signatureOf is the name and the type of a function, nil for another node.
func signatureOf(node ast.Node) (string, *ast.FuncType) {
	switch node := node.(type) {
	case *ast.FuncDecl:
		return node.Name.Name, node.Type
	case *ast.FuncLit:
		return "a function literal", node.Type
	}

	return "", nil
}

// parametersOf is the number of parameters of a function, without the context.Context that Go passes first to anything
// that reads or writes.
func parametersOf(function *ast.FuncType) int {
	taken := function.Params.NumFields()
	if taken > 0 && types.ExprString(function.Params.List[0].Type) == "context.Context" {
		return taken - 1
	}

	return taken
}

// carriesData tells whether a function is the constructor of a value that only holds data: it returns T{...}, with each
// parameter in a field, and nothing else. A constructor that returns &T{...} or an interface, or that takes a pointer,
// a function, an interface or a channel, receives what a service depends on, and its parameters count.
func carriesData(node ast.Node) bool {
	function, isDeclared := node.(*ast.FuncDecl)
	if !isDeclared || function.Recv != nil || slices.ContainsFunc(function.Type.Params.List, isDependency) {
		return false
	}

	built := builtBy(function)

	return built != nil && slices.Equal(sortedNames(fieldValues(built)), sortedNames(namesIn(function)))
}

// isDependency tells whether a parameter is written as what a service depends on, or has no name to put in a field.
func isDependency(parameter *ast.Field) bool {
	switch parameter.Type.(type) {
	case *ast.StarExpr, *ast.FuncType, *ast.InterfaceType, *ast.ChanType:
		return true
	}

	return len(parameter.Names) == 0
}

func sortedNames(names []string) []string {
	return slices.Sorted(slices.Values(names))
}

// builtBy is the T{...} that a function of result T returns, its only statement, nil for another function.
func builtBy(function *ast.FuncDecl) *ast.CompositeLit {
	if function.Body == nil || len(function.Body.List) != 1 {
		return nil
	}

	built := returnedLiteral(function.Body.List[0])
	if built == nil || !returns(function.Type.Results, built.Type) {
		return nil
	}

	return built
}

// returns tells whether the results of a function are one value of the type.
func returns(results *ast.FieldList, kind ast.Expr) bool {
	return results.NumFields() == 1 && types.ExprString(results.List[0].Type) == types.ExprString(kind)
}

// fieldValues are the names that the fields of a struct get, "" for a value that is no name, or for one without its
// field.
func fieldValues(built *ast.CompositeLit) []string {
	values := make([]string, len(built.Elts))

	for i, element := range built.Elts {
		if field, isKeyed := element.(*ast.KeyValueExpr); isKeyed {
			values[i] = nameIn(field)
		}
	}

	return values
}

// nameIn is the name that a field gets, "" for a value that is no name, and for a key that is none.
func nameIn(field *ast.KeyValueExpr) string {
	_, isField := field.Key.(*ast.Ident)

	value, isName := field.Value.(*ast.Ident)
	if !isField || !isName {
		return ""
	}

	return value.Name
}

// namesIn are the names of the parameters of a function.
func namesIn(function *ast.FuncDecl) []string {
	var names []string

	for _, parameter := range function.Type.Params.List {
		for _, name := range parameter.Names {
			names = append(names, name.Name)
		}
	}

	return names
}
