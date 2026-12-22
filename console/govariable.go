package console

import (
	"cmp"
	"go/ast"
	"slices"
)

// versionList is the list of the domains of the version, in routes/api.go or in its own file, or nil.
func (s *goSource) versionList(version int) *ast.CompositeLit {
	return cmp.Or(s.list(versionList(version)), s.list(domainList(version)))
}

// list is the slice literal of the package-level variable of that name, or nil: var v1Routes = []func(...){}.
func (s *goSource) list(name string) *ast.CompositeLit {
	spec, _ := s.variable(name)
	if spec == nil || len(spec.Values) != 1 {
		return nil
	}

	return sliceLiteral(spec.Values[0])
}

// sliceLiteral is the value when it is a slice literal, []T{...}, or nil.
func sliceLiteral(value ast.Expr) *ast.CompositeLit {
	list, ok := value.(*ast.CompositeLit)
	if !ok || !isSlice(list.Type) {
		return nil
	}

	return list
}

// isSlice tells whether the type is a slice type, []T.
func isSlice(kind ast.Expr) bool {
	array, ok := kind.(*ast.ArrayType)

	return ok && array.Len == nil
}

// variable is the package-level declaration of the variable of that name, alone or in a var ( ... ) block, and the
// declaration that holds it, or nil.
func (s *goSource) variable(name string) (*ast.ValueSpec, *ast.GenDecl) {
	var spec *ast.ValueSpec

	decl := findDecl(s.file.Decls, func(decl *ast.GenDecl) bool {
		spec = variableIn(decl.Specs, name)

		return spec != nil
	})

	return spec, decl
}

// variableIn is the spec that declares the variable of that name, or nil.
func variableIn(specs []ast.Spec, name string) *ast.ValueSpec {
	index := slices.IndexFunc(specs, func(spec ast.Spec) bool { return declares(spec, name) })
	if index < 0 {
		return nil
	}

	spec, _ := specs[index].(*ast.ValueSpec)

	return spec
}

// declares tells whether the spec declares the variable of that name.
func declares(spec ast.Spec, name string) bool {
	value, ok := spec.(*ast.ValueSpec)

	return ok && slices.ContainsFunc(value.Names, func(ident *ast.Ident) bool { return ident.Name == name })
}
