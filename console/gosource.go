package console

import (
	"bytes"
	"cmp"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
)

// goSource is a Go file of the project, parsed so that each change lands at a node of its syntax tree, such as the
// body of a function or a statement, never at a match of its text. The changes are spliced at the offsets of the
// nodes, which keeps every comment where it was, then the code is formatted.
type goSource struct {
	name  string
	code  []byte
	files *token.FileSet
	file  *ast.File
	edits []edit
}

// edit replaces the bytes from start to end with text.
type edit struct {
	start, end int
	text       string
}

func parseGo(name string, code []byte) (*goSource, error) {
	files := token.NewFileSet()

	file, err := parser.ParseFile(files, name, code, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	return &goSource{name: name, code: code, files: files, file: file}, nil
}

func (s *goSource) offset(pos token.Pos) int {
	return s.files.Position(pos).Offset
}

// insert adds the text at the position.
func (s *goSource) insert(pos token.Pos, text string) {
	at := s.offset(pos)
	s.edits = append(s.edits, edit{start: at, end: at, text: text})
}

// replace replaces the code of the node with the text.
func (s *goSource) replace(node ast.Node, text string) {
	s.edits = append(s.edits, edit{start: s.offset(node.Pos()), end: s.offset(node.End()), text: text})
}

// removeLine removes the statement with its indentation and the end of its line.
func (s *goSource) removeLine(statement ast.Stmt) {
	start := len(bytes.TrimRight(s.code[:s.offset(statement.Pos())], " \t"))
	s.edits = append(s.edits, edit{start: start, end: s.lineEnd(s.offset(statement.End())), text: ""})
}

// lineEnd is the offset after the newline that follows end, if one does.
func (s *goSource) lineEnd(end int) int {
	if end < len(s.code) && s.code[end] == '\n' {
		end++
	}

	return end
}

// source is the code with its edits, formatted.
func (s *goSource) source() ([]byte, error) {
	code := slices.Clone(s.code)
	edits := slices.SortedStableFunc(slices.Values(s.edits), func(a, b edit) int { return cmp.Compare(b.start, a.start) })

	for _, edit := range edits {
		code = slices.Concat(code[:edit.start], []byte(edit.text), code[edit.end:])
	}

	formatted, err := format.Source(code)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.name, err)
	}

	return formatted, nil
}

// function is the declaration of the function of that name, or nil.
func (s *goSource) function(name string) *ast.FuncDecl {
	return findDecl(s.file.Decls, func(function *ast.FuncDecl) bool {
		return function.Recv == nil && function.Name.Name == name
	})
}

// findDecl is the first declaration of type T that matches, or the zero T.
func findDecl[T ast.Decl](decls []ast.Decl, matches func(T) bool) T {
	var found T

	index := slices.IndexFunc(decls, func(decl ast.Decl) bool {
		typed, ok := decl.(T)

		return ok && matches(typed)
	})

	if index >= 0 {
		found, _ = decls[index].(T)
	}

	return found
}

// appendLine adds the text on a line of its own before the closing brace.
func (s *goSource) appendLine(rbrace token.Pos, text string) {
	brace := s.offset(rbrace)
	line := "\t" + text + "\n"

	if !bytes.HasSuffix(bytes.TrimRight(s.code[:brace], " \t"), []byte("\n")) {
		line = "\n" + line
	}

	s.insert(rbrace, line)
}

// appendElement adds the element on a line of its own at the end of the list, and the comma that a last element on
// the line of the closing brace lacks: {userRoutes} gives {userRoutes,\n\ttagRoutes,\n}.
func (s *goSource) appendElement(list *ast.CompositeLit, element string) {
	s.appendLine(list.Rbrace, element+",")

	if s.endsOnBraceLine(list) {
		s.insert(list.Elts[len(list.Elts)-1].End(), ",")
	}
}

// endsOnBraceLine tells whether the last element of the list is on the line of its closing brace.
func (s *goSource) endsOnBraceLine(list *ast.CompositeLit) bool {
	return len(list.Elts) > 0 &&
		s.files.Position(list.Elts[len(list.Elts)-1].End()).Line == s.files.Position(list.Rbrace).Line
}

// list is the composite literal of the package-level variable of that name, or nil: var v1Routes = []func(...){}.
func (s *goSource) list(name string) *ast.CompositeLit {
	spec := s.listSpec(name)
	if spec == nil {
		return nil
	}

	list, _ := spec.Values[0].(*ast.CompositeLit)

	return list
}

// listSpec is the declaration of the package-level variable of that name whose value is a composite literal, alone
// or in a var ( ... ) block, or nil.
func (s *goSource) listSpec(name string) *ast.ValueSpec {
	var found *ast.ValueSpec

	ast.Inspect(s.file, func(node ast.Node) bool {
		found = cmp.Or(found, listSpecOf(node, name))
		_, inFunction := node.(*ast.FuncDecl)

		return found == nil && !inFunction
	})

	return found
}

// listDoc is the documentation of the list: its own in a var ( ... ) block, that of its declaration otherwise.
func (s *goSource) listDoc(spec *ast.ValueSpec) *ast.CommentGroup {
	decl := findDecl(s.file.Decls, func(decl *ast.GenDecl) bool { return slices.Contains(decl.Specs, ast.Spec(spec)) })

	return cmp.Or(spec.Doc, decl.Doc)
}

// listSpecOf is the node when it declares the list of that name, or nil.
func listSpecOf(node ast.Node, name string) *ast.ValueSpec {
	value, _ := node.(*ast.ValueSpec)
	if value == nil || !namesOne(value, name) {
		return nil
	}

	return value
}

// namesOne tells whether the spec gives one composite literal, and so to one variable, of that name.
func namesOne(value *ast.ValueSpec, name string) bool {
	return value.Names[0].Name == name && isLiteral(value.Values)
}

// isLiteral tells whether the values are one composite literal.
func isLiteral(values []ast.Expr) bool {
	if len(values) != 1 {
		return false
	}

	_, ok := values[0].(*ast.CompositeLit)

	return ok
}

// appendToFunction adds the statement at the end of the body of the function of that name.
func (s *goSource) appendToFunction(name, statement string) error {
	function := s.function(name)
	if function == nil {
		return fmt.Errorf("%s has no func %s", s.name, name)
	}

	s.appendLine(function.Body.Rbrace, statement)

	return nil
}

// appCalls are the statements app.<method>(n, ...) of the file whose first argument is the integer n, in order.
// Any n matches when n is 0.
func (s *goSource) appCalls(method string, n int) []*ast.ExprStmt {
	var found []*ast.ExprStmt

	ast.Inspect(s.file, func(node ast.Node) bool {
		found = append(found, appCall(node, method, n)...)

		return true
	})

	return found
}

// appCall is the node when it is a statement app.<method>(n, ...), none otherwise.
func appCall(node ast.Node, method string, n int) []*ast.ExprStmt {
	if statement, ok := node.(*ast.ExprStmt); ok && isAppCall(statement.X, method, n) {
		return []*ast.ExprStmt{statement}
	}

	return nil
}

// isAppCall tells whether the expression is app.<method>(n, ...), any n when n is 0.
func isAppCall(expression ast.Expr, method string, n int) bool {
	call, ok := expression.(*ast.CallExpr)

	return ok && callsApp(call.Fun, method) && takesFirst(call.Args, n)
}

// callsApp tells whether the function of a call is app.<method>.
func callsApp(function ast.Expr, method string) bool {
	selector, ok := function.(*ast.SelectorExpr)

	return ok && selector.Sel.Name == method && isNamed(selector.X, "app")
}

// isNamed tells whether the expression is the identifier name.
func isNamed(expression ast.Expr, name string) bool {
	identifier, ok := expression.(*ast.Ident)

	return ok && identifier.Name == name
}

// takesFirst tells whether the first argument is the integer n, any first argument when n is 0.
func takesFirst(args []ast.Expr, n int) bool {
	return len(args) > 0 && (n == 0 || isInteger(args[0], n))
}

// isInteger tells whether the expression is the integer literal n.
func isInteger(expression ast.Expr, n int) bool {
	literal, ok := expression.(*ast.BasicLit)

	return ok && literal.Kind == token.INT && literal.Value == strconv.Itoa(n)
}

// addImport imports the package when the file does not: in the first import ( ... ), or in an import of its own after
// the package clause.
func (s *goSource) addImport(path string) {
	quoted := strconv.Quote(path)

	if slices.ContainsFunc(s.file.Imports, func(spec *ast.ImportSpec) bool { return spec.Path.Value == quoted }) {
		return
	}

	at, before := s.importPlace()
	s.insert(at, before+quoted)
}

// importPlace is where an import goes, and what comes before it.
func (s *goSource) importPlace() (token.Pos, string) {
	block := s.importBlock()
	if block == nil {
		return s.file.Name.End(), "\n\nimport "
	}

	return block.Lparen + 1, "\n\t"
}

// importBlock is the first import ( ... ) of the file, or nil.
func (s *goSource) importBlock() *ast.GenDecl {
	return findDecl(s.file.Decls, func(block *ast.GenDecl) bool {
		return block.Tok == token.IMPORT && block.Lparen.IsValid()
	})
}
