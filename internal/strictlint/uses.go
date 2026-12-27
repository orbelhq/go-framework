package strictlint

import (
	"go/ast"
	"go/types"
)

// fileTables checks what a file does with the tables, once a line.
type fileTables struct {
	*tableCheck

	from  typedFile
	at    filePlace
	lines map[int]bool
}

// checkClients reports each package out of the project that reaches a database, whatever its name, in a file of a
// domain that opens no table. Only bootstrap/ sets one up, such as one that keeps the sessions.
func (f *fileTables) checkClients() {
	if f.at.reach == opens || f.at.domain == "" {
		return
	}

	for _, spec := range f.from.syntax.Imports {
		if used := f.project.listed[pathOf(spec)]; used.reachesDatabase() {
			f.project.report(f.project.files.PositionFor(spec.Pos(), false), used.ImportPath+
				" is refused here: it reaches a database")
		}
	}
}

// visit reports the expression when the file may not use it.
func (f *fileTables) visit(node ast.Node, above []ast.Node) bool {
	expression, ok := node.(ast.Expr)
	if !ok {
		return true
	}

	reason := f.refusal(expression, above)
	at := f.project.files.PositionFor(node.Pos(), false)

	if reason != "" && !f.lines[at.Line] {
		f.lines[at.Line] = true
		f.project.report(at, types.ExprString(expression)+" "+reason)
	}

	return true
}

// refusal says why the file may not use the expression, nothing when it may.
func (f *fileTables) refusal(expression ast.Expr, above []ast.Node) string {
	if store := f.stores.of(f.from, expression); store != nil {
		return f.leadRefusal(f.placeOf(store), expression, above)
	}

	switch f.at.reach {
	case closed:
		return f.closedRefusal(expression)
	case hands:
		return f.handsRefusal(expression, above)
	}

	return ""
}

func (f *fileTables) closedRefusal(expression ast.Expr) string {
	if f.from.holds(expression) == nothing {
		return ""
	}

	return "gives the tables: only the service opens them, or the infrastructure of a domain in layers"
}

func (f *fileTables) handsRefusal(expression ast.Expr, above []ast.Node) string {
	switch held := f.from.holds(expression); {
	case held == opened:
		return "opens the tables here: give the storage to the service, or to an adapter"
	case held == handle && !f.isGiven(expression, above):
		return "is used here: give the storage, by this type, to the service or to an adapter"
	}

	return f.manyRefusal(expression, above)
}

// leadRefusal says why the file may not use a name of the place, which leads to the tables.
func (f *fileTables) leadRefusal(to filePlace, expression ast.Expr, above []ast.Node) string {
	if to.layer == "domain" {
		return f.portRefusal(expression, above)
	}

	return f.storeRefusal(to, expression, above)
}

// storeRefusal says why the file may not use a name that a flat domain, or its infrastructure, declares.
func (f *fileTables) storeRefusal(to filePlace, expression ast.Expr, above []ast.Node) string {
	switch {
	case f.isRefusedByImport(to):
		return ""
	case f.at.domain != to.domain:
		return "leads to the tables of " + to.domain + ": call its service instead"
	case f.at.reach == opens:
		return ""
	case f.at.name == "module.go":
		return f.moduleRefusal(expression, above)
	}

	return "leads to the tables: only the service uses it"
}

// portRefusal says why the file may not use a port of its domain: what answers HTTP calls a use case.
func (f *fileTables) portRefusal(expression ast.Expr, above []ast.Node) string {
	switch {
	case f.at.name == "module.go":
		return f.moduleRefusal(expression, above)
	case f.at.answers():
		return "leads to the tables: call a use case, which uses this port"
	}

	return ""
}

// isRefusedByImport tells whether the rule of the layers refuses already what the file imports.
func (f *fileTables) isRefusedByImport(to filePlace) bool {
	if f.at.domain != to.domain {
		return to.layer == "infrastructure"
	}

	_, isLayer := lowerLayers[f.at.layer]

	return isLayer && f.at.layer != to.layer
}
