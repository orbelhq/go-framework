package strictlint

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
)

// maxDepth is the deepest a block may be nested in a function; maxParameters the most parameters that a function takes,
// its receiver and a leading context.Context not counted.
const (
	maxDepth      = 2
	maxParameters = 3
)

// walker checks the nodes of a file as ast.Inspect visits them. stack holds the nodes entered and not yet left,
// with the depth that each one adds.
type walker struct {
	files    *token.FileSet
	findings []Finding
	stack    []frame
	depth    int
}

type frame struct {
	node  ast.Node
	nests int
}

func (w *walker) visit(node ast.Node) bool {
	if node == nil {
		w.leave()

		return false
	}

	w.enter(node)

	return true
}

func (w *walker) enter(node ast.Node) {
	nests := w.nests(node)
	w.depth += nests
	w.stack = append(w.stack, frame{node: node, nests: nests})
	w.checkDepth(node, nests)
	w.checkDeclaration(node)
	w.checkParameters(node)
}

func (w *walker) leave() {
	last := w.stack[len(w.stack)-1]
	w.stack = w.stack[:len(w.stack)-1]
	w.depth -= last.nests
}

// nests is 1 for a node that opens a nested block: if, for, range, switch, type switch, select and a function literal.
// An else if continues the if it belongs to.
func (w *walker) nests(node ast.Node) int {
	if !opensBlock(node) || w.continuesIf(node) {
		return 0
	}

	return 1
}

func opensBlock(node ast.Node) bool {
	switch node.(type) {
	case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt,
		*ast.FuncLit:
		return true
	}

	return false
}

// continuesIf tells whether the node is the else if of the node that holds it.
func (w *walker) continuesIf(node ast.Node) bool {
	parent, ok := w.stack[len(w.stack)-1].node.(*ast.IfStmt)

	return ok && parent.Else == node
}

func (w *walker) checkDepth(node ast.Node, nests int) {
	if nests == 0 || w.depth <= maxDepth {
		return
	}

	w.report(node, "nesting", fmt.Sprintf("block nested %d deep, the limit is %d", w.depth, maxDepth))
}

// checkParameters reports a function, a method or a function literal that takes too many parameters.
func (w *walker) checkParameters(node ast.Node) {
	name, kind := signatureOf(node)
	if kind == nil {
		return
	}

	if taken := parametersOf(kind); taken > maxParameters {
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

// report adds a finding at the node, in the file as it is written: a line directive does not move it.
func (w *walker) report(node ast.Node, rule, message string) {
	position := w.files.PositionFor(node.Pos(), false)
	w.findings = append(w.findings, Finding{Position: position, Rule: rule, Message: message})
}
