package console

import (
	"bytes"
	"cmp"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/scanner"
	"go/token"
	"slices"
	"strconv"
	"strings"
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
	s.insert(rbrace, s.lineBefore(rbrace, text))
}

// lineBefore is the text on a line of its own, to insert before the closing brace.
func (s *goSource) lineBefore(rbrace token.Pos, text string) string {
	if bytes.HasSuffix(bytes.TrimRight(s.code[:s.offset(rbrace)], " \t"), []byte("\n")) {
		return "\t" + text + "\n"
	}

	return "\n\t" + text + "\n"
}

// appendElement adds the element on a line of its own at the end of the list, after the comma that its last element
// lacks: {userRoutes} gives {userRoutes,\n\ttagRoutes,\n}.
func (s *goSource) appendElement(list *ast.CompositeLit, element string) {
	line := s.lineBefore(list.Rbrace, element+",")

	if s.lacksComma(list) {
		line = "," + line
	}

	s.insert(list.Rbrace, line)
}

// lacksComma tells whether the last element of the list has no comma after it: comments do not count.
func (s *goSource) lacksComma(list *ast.CompositeLit) bool {
	if len(list.Elts) == 0 {
		return false
	}

	after := s.code[s.offset(list.Elts[len(list.Elts)-1].End()):s.offset(list.Rbrace)]

	var tokens scanner.Scanner

	tokens.Init(token.NewFileSet().AddFile(s.name, -1, len(after)), after, nil, 0)
	_, next, _ := tokens.Scan()

	return next != token.COMMA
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

// importDomain imports the façade of the domain, after the last import of the module of the project, or at the end of
// the import ( ... ).
func (s *goSource) importDomain(d domain) {
	path := d.Module + "/internal/" + d.Package

	block := s.importBlock()
	if block == nil {
		s.addImport(path)

		return
	}

	s.insert(lastImport(block, d.Module+"/"), "\n\t"+strconv.Quote(path))
}

// lastImport is the end of the last import of the block whose path starts with the prefix, or the end of the block when
// there is none.
func lastImport(block *ast.GenDecl, prefix string) token.Pos {
	imports := slices.DeleteFunc(slices.Clone(block.Specs), func(spec ast.Spec) bool { return !isImportOf(spec, prefix) })
	if len(imports) == 0 {
		return block.Rparen
	}

	return imports[len(imports)-1].End()
}

// isImportOf tells whether the spec imports a path that starts with the prefix.
func isImportOf(spec ast.Spec, prefix string) bool {
	imported, ok := spec.(*ast.ImportSpec)

	return ok && strings.HasPrefix(imported.Path.Value, `"`+prefix)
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
