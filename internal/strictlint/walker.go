package strictlint

import (
	"fmt"
	"go/ast"
	"go/token"
)

// maxDepth is the deepest a block may be nested in a function; maxLines the most lines of a function, its comments and
// the list of routes that it returns not counted; maxParameters the most parameters that a function takes, its receiver
// and a leading context.Context not counted, but for a constructor that only carries data.
const (
	maxDepth      = 2
	maxLines      = 20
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

// report adds a finding at the node, in the file as it is written: a line directive does not move it.
func (w *walker) report(node ast.Node, rule, message string) {
	position := w.files.PositionFor(node.Pos(), false)
	w.findings = append(w.findings, Finding{Position: position, Rule: rule, Message: message})
}

// lineOf is the line of a position in the file as it is written.
func (w *walker) lineOf(at token.Pos) int {
	return w.files.PositionFor(at, false).Line
}
