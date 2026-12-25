package strictlint

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
)

// addPorts adds the ports: the interfaces of a layer domain that a store implements. A value of one is the adapter,
// which only a use case calls.
func (c *tableCheck) addPorts() {
	known := slices.Collect(maps.Keys(c.stores))

	for _, source := range c.project.sources {
		for _, port := range c.interfacesOf(source) {
			c.stores[port.Object] = slices.ContainsFunc(known, port.isFilledBy)
		}
	}
}

// interfacesOf are the interfaces that the file declares when it is in a layer domain.
func (c *tableCheck) interfacesOf(source typedFile) []port {
	if c.places[source.name].layer != "domain" {
		return nil
	}

	var found []port

	for _, next := range c.declarationsOf(source) {
		if _, isType := next.object.(*types.TypeName); isType && types.IsInterface(next.object.Type()) {
			found = append(found, port{next.object})
		}
	}

	return found
}

// port is an interface that a layer domain declares.
type port struct{ types.Object }

// isFilledBy tells whether the store is a type whose values, or the pointers to them, fill the port.
func (p port) isFilledBy(store types.Object) bool {
	if _, isType := store.(*types.TypeName); !isType {
		return false
	}

	methods := p.Type().Underlying().(*types.Interface)

	return !methods.Empty() && types.Implements(types.NewPointer(store.Type()), methods)
}

// moduleRefusal says why the module may not use an adapter so: it builds it, and gives it to the use cases.
func (f *fileTables) moduleRefusal(expression ast.Expr, above []ast.Node) string {
	switch {
	case f.isCalled(above):
		return "leads to the tables: the module gives it to a use case, and calls none of its methods"
	case f.isFunction(expression):
		return f.builderRefusal(expression)
	case f.isName(expression, above):
		return ""
	}

	return f.adapterRefusal(expression, above)
}

// builderRefusal says why the module may not call a function that leads to the tables: it gives no store.
func (f *fileTables) builderRefusal(function ast.Expr) string {
	results := f.from.info.TypeOf(function).(*types.Signature).Results()
	if results.Len() > 0 && f.isStore(results.At(0).Type()) {
		return ""
	}

	return "leads to the tables: a function that the module calls gives the adapter, under its own type"
}

// adapterRefusal says why the module may not give the adapter to what takes it.
func (f *fileTables) adapterRefusal(adapter ast.Expr, above []ast.Node) string {
	to := f.placeOfTaker(adapter, above)

	if to.answers() {
		return "leads to the tables: the module gives it to a use case, never to what answers HTTP"
	}

	if isUseCase := to.domain != "" && to.name != "module.go"; isUseCase || f.isStore(f.targetOf(adapter, above)) {
		return ""
	}

	return "leads to the tables, which this other type would hide: give it to a use case"
}

// isCalled tells whether the innermost node selects a field or a method.
func (f *fileTables) isCalled(above []ast.Node) bool {
	selector, ok := above[len(above)-1].(*ast.SelectorExpr)

	return ok && f.from.info.Selections[selector] != nil
}

// isFunction tells whether the expression is a function.
func (f *fileTables) isFunction(expression ast.Expr) bool {
	_, ok := f.from.info.TypeOf(expression).(*types.Signature)

	return ok
}

func (f *fileTables) isStore(of types.Type) bool {
	named := namedOf(of)

	return named != nil && f.stores[named]
}

// placeOfTaker is the place of what takes the value, empty out of the domains.
func (f *fileTables) placeOfTaker(expression ast.Expr, above []ast.Node) filePlace {
	if to := f.receiverOf(expression, above); to != nil {
		return f.placeOf(to)
	}

	return filePlace{}
}

// manyRefusal says why the file may not pass on the results of a call: one of them is the database or an adapter, and
// what takes them has another type, which would hide it.
func (f *fileTables) manyRefusal(expression ast.Expr, above []ast.Node) string {
	results, _ := f.from.info.TypeOf(expression).(*types.Tuple)
	taken := f.takenBy(above)

	for at := range results.Len() {
		if of := results.At(at).Type(); f.isKept(of) && !taken(at, of) {
			return "gives the tables, which another type would hide here: keep its type"
		}
	}

	return ""
}

// isKept tells whether a value of the type is the database or an adapter.
func (f *fileTables) isKept(of types.Type) bool {
	return f.isStore(of) || holdingOf(of) == handle
}

// takenBy tells whether the statement that takes the results of a call keeps the type of the one at an index.
func (f *fileTables) takenBy(above []ast.Node) func(at int, of types.Type) bool {
	switch parent := above[len(above)-1].(type) {
	case *ast.AssignStmt:
		return func(at int, of types.Type) bool {
			return parent.Tok == token.DEFINE || types.Identical(f.from.info.TypeOf(parent.Lhs[at]), of)
		}
	case *ast.ValueSpec:
		return func(at int, of types.Type) bool {
			return types.Identical(f.from.info.Defs[parent.Names[at]].Type(), of)
		}
	case *ast.ReturnStmt:
		return func(at int, of types.Type) bool {
			return types.Identical(f.resultsAround(above).At(at).Type(), of)
		}
	}

	return func(int, types.Type) bool { return false }
}
