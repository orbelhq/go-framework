package strictlint

import (
	"fmt"
	"go/ast"
	"slices"
)

// checkLengths reports each function of the file that is too long, without its comments and the list of routes that it
// returns.
func (w *walker) checkLengths(file *ast.File) {
	for _, declared := range file.Decls {
		if function, isFunction := declared.(*ast.FuncDecl); isFunction && function.Body != nil {
			w.checkLength(file, function)
		}
	}
}

func (w *walker) checkLength(file *ast.File, function *ast.FuncDecl) {
	lines := w.linesInside(file, function)
	if list := routeList(file, function.Body); list != nil {
		lines -= w.linesInside(file, list)
	}

	if lines > maxLines {
		w.report(function, "length", fmt.Sprintf("%s has %d lines, the limit is %d", function.Name.Name, lines, maxLines))
	}
}

// linesInside is the number of lines between the first and the last of the node, without its comments.
func (w *walker) linesInside(file *ast.File, node ast.Node) int {
	first, last := w.lineOf(node.Pos()), w.lineOf(node.End())
	lines := max(last-first-1, 0)

	for _, group := range file.Comments {
		if w.lineOf(group.Pos()) > first && w.lineOf(group.End()) < last {
			lines -= len(group.List)
		}
	}

	return lines
}

// routeList is the orbel.Routes{...} that a function returns at its end, nil without one: its lines declare, they
// decide nothing. A list that holds a function literal is code like any other.
func routeList(file *ast.File, body *ast.BlockStmt) *ast.CompositeLit {
	if len(body.List) == 0 {
		return nil
	}

	list := returnedLiteral(body.List[len(body.List)-1])
	if list == nil || !isRoutes(file, list.Type) || holdsFunction(list) {
		return nil
	}

	return list
}

// returnedLiteral is the T{...} that a statement returns alone, nil for another statement.
func returnedLiteral(statement ast.Stmt) *ast.CompositeLit {
	end, isReturn := statement.(*ast.ReturnStmt)
	if !isReturn || len(end.Results) != 1 {
		return nil
	}

	literal, _ := end.Results[0].(*ast.CompositeLit)

	return literal
}

// isRoutes tells whether the type is the Routes of the core, by the name that the file imports it with.
func isRoutes(file *ast.File, kind ast.Expr) bool {
	selected, isSelected := kind.(*ast.SelectorExpr)
	if !isSelected || selected.Sel.Name != "Routes" {
		return false
	}

	from, isPackage := selected.X.(*ast.Ident)

	return isPackage && slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool {
		return pathOf(spec) == orbelPackage && nameOf(spec) == from.Name
	})
}

// nameOf is the name of the core in the file that imports it.
func nameOf(spec *ast.ImportSpec) string {
	if spec.Name != nil {
		return spec.Name.Name
	}

	return "orbel"
}

func holdsFunction(list *ast.CompositeLit) bool {
	for node := range ast.Preorder(list) {
		if _, isFunction := node.(*ast.FuncLit); isFunction {
			return true
		}
	}

	return false
}
