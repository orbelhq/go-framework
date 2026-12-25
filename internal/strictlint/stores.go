package strictlint

import (
	"go/ast"
	"go/types"
)

// declaration is what a file declares out of any function: a name, or a method for its type, with its source.
type declaration struct {
	object types.Object
	node   ast.Node
	from   typedFile
}

// stores are the names that lead to the tables: those that hold them, and those that use such a name, through any
// number of files. The service stops the chain: it is what the others call instead of the tables.
type stores map[types.Object]bool

// leading are the stores of the declarations.
func leading(declared []declaration) stores {
	found := stores{}

	for grows := true; grows; {
		grows = found.grow(declared)
	}

	return found
}

// grow adds the declarations that use the tables or a store, and tells whether there was any new one.
func (s stores) grow(declared []declaration) bool {
	known := len(s)

	for _, next := range declared {
		if next.object != nil && !s[next.object] && s.leads(next) {
			s[next.object] = true
		}
	}

	return len(s) > known
}

// leads tells whether a part of the declaration holds the tables, or uses a store.
func (s stores) leads(next declaration) bool {
	for node := range ast.Preorder(next.node) {
		if expression, ok := node.(ast.Expr); ok && s.leadsBy(next.from, expression) {
			return true
		}
	}

	return false
}

// holds is what the expression gives of the tables, by its type or by the method that it selects.
func (t typedFile) holds(expression ast.Expr) holding {
	if selector, ok := expression.(*ast.SelectorExpr); ok {
		if through := receiverOf(t.info.Selections[selector]); through != nil {
			return max(holdingOf(through), holdingOf(t.info.TypeOf(expression)))
		}
	}

	return holdingOf(t.info.TypeOf(expression))
}

// leadsBy tells whether the expression holds the tables or is a store.
func (s stores) leadsBy(from typedFile, expression ast.Expr) bool {
	return from.holds(expression) != nothing || s.of(from, expression) != nil
}

// of is the store that the expression is, nil for any other.
func (s stores) of(from typedFile, expression ast.Expr) types.Object {
	if name, ok := expression.(*ast.Ident); ok {
		if used := originOf(from.info.Uses[name]); s[used] {
			return used
		}
	}

	if named := namedOf(from.info.TypeOf(expression)); named != nil && s[named] {
		return named
	}

	return nil
}

// originOf is the function that a use of a generic one instantiates, and any other object itself.
func originOf(used types.Object) types.Object {
	if function, ok := used.(*types.Func); ok {
		return function.Origin()
	}

	return used
}

// declarationsOf are the declarations of the file that may lead to the tables.
func (c *tableCheck) declarationsOf(from typedFile) []declaration {
	var found []declaration

	for _, next := range from.syntax.Decls {
		switch next := next.(type) {
		case *ast.FuncDecl:
			found = append(found, declaration{c.ownerOf(from, next), next, from})
		case *ast.GenDecl:
			found = append(found, specsOf(from, next)...)
		}
	}

	return found
}

// ownerOf is what a function leads to the tables for: itself, or for a method of a type of such a file, the type. A
// method of the service is a use case, wherever its file is, and leads nowhere.
func (c *tableCheck) ownerOf(from typedFile, function *ast.FuncDecl) types.Object {
	method, ok := from.info.Defs[function.Name].(*types.Func)
	if !ok || method.Signature().Recv() == nil {
		return from.info.Defs[function.Name]
	}

	receiver := namedOf(method.Signature().Recv().Type())

	switch at := c.placeOf(receiver); {
	case at.isFree:
		return receiver
	case at.name == "service.go":
		return nil
	}

	return method
}

// specsOf are the types, the variables and the constants of the declaration.
func specsOf(from typedFile, group *ast.GenDecl) []declaration {
	var found []declaration

	for _, spec := range group.Specs {
		for _, name := range namesOf(spec) {
			found = append(found, declaration{from.info.Defs[name], spec, from})
		}
	}

	return found
}

// namesOf are the names that a type or a variable declares, none for an import.
func namesOf(spec ast.Spec) []*ast.Ident {
	switch spec := spec.(type) {
	case *ast.TypeSpec:
		return one(spec.Name)
	case *ast.ValueSpec:
		return spec.Names
	}

	return nil
}
