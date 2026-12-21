package console

import (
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
	start, end := s.offset(statement.Pos()), s.offset(statement.End())

	for start > 0 && (s.code[start-1] == ' ' || s.code[start-1] == '\t') {
		start--
	}

	if end < len(s.code) && s.code[end] == '\n' {
		end++
	}

	s.edits = append(s.edits, edit{start: start, end: end, text: ""})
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
	for _, decl := range s.file.Decls {
		if function, ok := decl.(*ast.FuncDecl); ok && function.Recv == nil && function.Name.Name == name {
			return function
		}
	}

	return nil
}

// appendTo adds the statement at the end of the body of the function.
func (s *goSource) appendTo(function *ast.FuncDecl, statement string) {
	brace := s.offset(function.Body.Rbrace)
	line := "\t" + statement + "\n"

	if brace == 0 || s.code[brace-1] != '\n' {
		line = "\n" + line
	}

	s.insert(function.Body.Rbrace, line)
}

// appCalls are the statements app.<method>(n, ...) of the file whose first argument is the integer n, in order.
// Any n matches when n is 0.
func (s *goSource) appCalls(method string, n int) []*ast.ExprStmt {
	var found []*ast.ExprStmt

	ast.Inspect(s.file, func(node ast.Node) bool {
		if statement, ok := node.(*ast.ExprStmt); ok && isAppCall(statement.X, method, n) {
			found = append(found, statement)
		}

		return true
	})

	return found
}

// isAppCall tells whether the expression is app.<method>(n, ...), any n when n is 0.
func isAppCall(expression ast.Expr, method string, n int) bool {
	call, ok := expression.(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		return false
	}

	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != method {
		return false
	}

	receiver, ok := selector.X.(*ast.Ident)
	if !ok || receiver.Name != "app" {
		return false
	}

	literal, ok := call.Args[0].(*ast.BasicLit)

	return n == 0 || ok && literal.Kind == token.INT && literal.Value == strconv.Itoa(n)
}

// addImport imports the package when the file does not: in its first import ( ... ), or in an import of its own
// after the package clause.
func (s *goSource) addImport(path string) {
	quoted := strconv.Quote(path)

	for _, spec := range s.file.Imports {
		if spec.Path.Value == quoted {
			return
		}
	}

	for _, decl := range s.file.Decls {
		if block, ok := decl.(*ast.GenDecl); ok && block.Tok == token.IMPORT && block.Lparen.IsValid() {
			s.insert(block.Lparen+1, "\n\t"+quoted)

			return
		}
	}

	s.insert(s.file.Name.End(), "\n\nimport "+quoted)
}
