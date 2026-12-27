package strictlint

import (
	"go/ast"
	"go/types"
	"slices"
)

// isGiven tells whether the file only passes the database on: under its own type, to a variable, a field, a result or a
// parameter, since another type would hide it.
func (f *fileTables) isGiven(expression ast.Expr, above []ast.Node) bool {
	if f.isName(expression, above) {
		return true
	}

	if selector, ok := expression.(*ast.SelectorExpr); ok && receiverOf(f.from.info.Selections[selector]) != nil {
		return selector.Sel.Name == "Replica"
	}

	return holdingOf(f.targetOf(expression, above)) == handle
}

// isName tells whether the expression is a type, or only names what another one or a declaration is.
func (f *fileTables) isName(expression ast.Expr, above []ast.Node) bool {
	name, ok := expression.(*ast.Ident)
	if !ok {
		return f.from.info.Types[expression].IsType()
	}

	switch parent := above[len(above)-1].(type) {
	case *ast.SelectorExpr:
		return parent.Sel == name
	case *ast.KeyValueExpr:
		return parent.Key == name
	}

	return f.from.info.Defs[name] != nil || f.from.info.Types[expression].IsType()
}

// targetOf is the type under which the value goes on, nil when it does not.
func (f *fileTables) targetOf(value ast.Expr, above []ast.Node) types.Type {
	outer := above[:len(above)-1]

	switch parent := above[len(above)-1].(type) {
	case *ast.ParenExpr, *ast.StarExpr, *ast.UnaryExpr, *ast.BinaryExpr, *ast.SelectorExpr:
		return f.from.info.TypeOf(value)
	case *ast.CallExpr:
		return f.parameterOf(parent, value)
	case *ast.KeyValueExpr:
		return f.fieldOf(outer[len(outer)-1].(*ast.CompositeLit), parent)
	case *ast.CompositeLit:
		return f.fieldOf(parent, value)
	}

	return f.variableOf(value, above)
}

// variableOf is the type of the variable or of the result that a statement gives the value to.
func (f *fileTables) variableOf(value ast.Expr, above []ast.Node) types.Type {
	switch parent := above[len(above)-1].(type) {
	case *ast.AssignStmt:
		if at := slices.Index(parent.Rhs, value); at >= 0 {
			return f.from.info.TypeOf(parent.Lhs[at])
		}

		return f.from.info.TypeOf(value)
	case *ast.ValueSpec:
		return f.from.info.Defs[parent.Names[slices.Index(parent.Values, value)]].Type()
	case *ast.ReturnStmt:
		return f.resultsAround(above).At(slices.Index(parent.Results, value)).Type()
	}

	return nil
}

// resultsAround are the results of the innermost function that the nodes are in.
func (f *fileTables) resultsAround(above []ast.Node) *types.Tuple {
	var results *types.Tuple

	for _, node := range above {
		switch node := node.(type) {
		case *ast.FuncLit:
			results = f.from.info.TypeOf(node).(*types.Signature).Results()
		case *ast.FuncDecl:
			results = f.from.info.Defs[node.Name].Type().(*types.Signature).Results()
		}
	}

	return results
}

// fieldOf is the type of the field, or of the element, that the value fills.
func (f *fileTables) fieldOf(whole *ast.CompositeLit, value ast.Expr) types.Type {
	pair, isPair := value.(*ast.KeyValueExpr)

	switch of := f.filledBy(whole).(type) {
	case *types.Struct:
		if isPair {
			return f.from.info.TypeOf(pair.Key)
		}

		return of.Field(slices.Index(whole.Elts, value)).Type()
	case interface{ Elem() types.Type }:
		return of.Elem()
	}

	return nil
}

// filledBy is the struct or the list that the literal fills. In a list of pointers, that of an element is a pointer.
func (f *fileTables) filledBy(whole *ast.CompositeLit) types.Type {
	of := f.from.info.TypeOf(whole).Underlying()
	if pointer, ok := of.(*types.Pointer); ok {
		return pointer.Elem().Underlying()
	}

	return of
}

// parameterOf is the type of the parameter that the argument fills. A generic one has no type of its own, and would
// hide the database.
func (f *fileTables) parameterOf(call *ast.CallExpr, argument ast.Expr) types.Type {
	if f.from.info.Types[call.Fun].IsType() {
		return f.from.info.TypeOf(call.Fun)
	}

	signature := f.from.info.TypeOf(call.Fun).Underlying().(*types.Signature)

	if called := f.calledBy(call); called != nil {
		if f.isOutside(called.Pkg().Path()) {
			return f.from.info.TypeOf(argument)
		}

		if !f.isFor(call, called.Pkg().Path()) {
			return nil
		}

		signature = called.Origin().Signature()
	}

	return parameterAt(signature, slices.Index(call.Args, argument))
}

func parameterAt(signature *types.Signature, at int) types.Type {
	last := signature.Params().Len() - 1

	if many, ok := signature.Params().At(min(at, last)).Type().(*types.Slice); ok && signature.Variadic() && at >= last {
		return many.Elem()
	}

	return signature.Params().At(at).Type()
}

// isOutside tells whether the package is of the core beside its tables, or of a library: what it takes, it keeps.
func (f *fileTables) isOutside(path string) bool {
	to := f.project.listed[path]

	return to.DepOnly && !to.Standard && !isUnder(path, append([]string{storePackage, databasePackage}, libraries...))
}

// isFor tells whether the call gives the database on: a function of the standard library or of the tables uses it here,
// unless it gives the database back, as store.New does.
func (f *fileTables) isFor(call *ast.CallExpr, path string) bool {
	return !f.project.listed[path].DepOnly || holdingOf(f.from.info.TypeOf(call)) == handle
}

// calledBy is the function that the call names, nil for a value or a function of the language.
func (f *fileTables) calledBy(call *ast.CallExpr) *types.Func {
	called := ast.Unparen(call.Fun)

	switch generic := called.(type) {
	case *ast.IndexExpr:
		called = generic.X
	case *ast.IndexListExpr:
		called = generic.X
	}

	if selector, ok := called.(*ast.SelectorExpr); ok {
		called = selector.Sel
	}

	if name, ok := called.(*ast.Ident); ok {
		function, _ := f.from.info.Uses[name].(*types.Func)

		return function
	}

	return nil
}

// receiverOf is what the value is given to: the function that takes it, or the struct whose field it fills; nil for any
// other use.
func (f *fileTables) receiverOf(value ast.Expr, above []ast.Node) types.Object {
	outer := above[:len(above)-1]

	switch parent := above[len(above)-1].(type) {
	case *ast.CallExpr:
		return f.takerOf(parent, value)
	case *ast.CompositeLit:
		return declaredAs(f.from.info.TypeOf(parent))
	case ast.Expr:
		return f.receiverOf(parent, outer)
	}

	return nil
}

// takerOf is the function that takes the value, nil when the call does not name it.
func (f *fileTables) takerOf(call *ast.CallExpr, value ast.Expr) types.Object {
	if called := f.calledBy(call); called != nil && slices.Contains(call.Args, value) {
		return called
	}

	return nil
}

// declaredAs is the name that declares the type, nil for a type without a name.
func declaredAs(of types.Type) types.Object {
	if named := namedOf(of); named != nil {
		return named
	}

	return nil
}
