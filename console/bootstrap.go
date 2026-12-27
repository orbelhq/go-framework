package console

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"strconv"

	"github.com/orbelhq/go-framework/v3/internal/domains"
)

// appFile is what the project adds to Orbel: its middlewares, its seeds, its versions.
const appFile = "bootstrap/app.go"

// readApp reads and parses appFile.
func (p project) readApp() (*goSource, error) {
	code, err := p.root.ReadFile(appFile)
	if err != nil {
		return nil, err
	}

	return parseGo(appFile, code)
}

// generated is the file of the domains, with those that a command is about to add.
func (p project) generated(added ...domains.Domain) (change, error) {
	code, err := domains.Code(p.root.FS(), added...)

	return change{file: domains.File, code: code}, err
}

// addFirst adds a line at the start of the function configure.
func (s *goSource) addFirst(line string) error {
	declared := s.function("configure")
	if declared == nil {
		return errors.New(appFile + " has no func configure(app *orbel.App)")
	}

	s.insert(declared.Body.Lbrace+1, "\n\t"+line+"\n")

	return nil
}

// addArgument adds an argument at the end of a call of app.
func (s *goSource) addArgument(call *ast.CallExpr, argument string) error {
	if call.Ellipsis.IsValid() {
		first := s.text(call.Pos(), call.Args[0].End())

		return fmt.Errorf("%s, ...) of %s takes a list: add %s to it", first, s.name, argument)
	}

	s.insert(call.Args[len(call.Args)-1].End(), ",\n\t\t"+argument)

	return nil
}

// lastVersion is the last version that the API opens: 1 without app.Versions(n).
func (s *goSource) lastVersion() (int, error) {
	calls := s.appCalls("Versions", 0)
	if len(calls) == 0 {
		return 1, nil
	}

	last := integerOf(calls[0].Args[0])
	if last == 0 {
		return 0, fmt.Errorf("%s of %s takes a number: write it to open another version", s.textOf(calls[0]), s.name)
	}

	return last, nil
}

// openVersions opens the versions up to the last one given.
func (s *goSource) openVersions(last int) error {
	calls := s.appCalls("Versions", 0)
	if len(calls) == 0 {
		return s.addFirst(fmt.Sprintf("app.Versions(%d)", last))
	}

	s.replace(calls[0].Args[0], strconv.Itoa(last))

	return nil
}

// integerOf is the value of an integer literal, 0 for any other expression.
func integerOf(expression ast.Expr) int {
	literal, ok := expression.(*ast.BasicLit)
	if !ok {
		return 0
	}

	n, _ := strconv.Atoi(literal.Value)

	return n
}

// appCalls are the calls app.<method>(n, ...) of the file, in order, whose first argument is the integer n, or any
// when n is 0.
func (s *goSource) appCalls(method string, n int) []*ast.CallExpr {
	var found []*ast.CallExpr

	ast.Inspect(s.file, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok && callsApp(call, method) && (n == 0 || integerOf(call.Args[0]) == n) {
			found = append(found, call)
		}

		return true
	})

	return found
}

// callsApp tells whether the call is app.<method> with an argument.
func callsApp(call *ast.CallExpr, method string) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != method || len(call.Args) == 0 {
		return false
	}

	app, ok := selector.X.(*ast.Ident)

	return ok && app.Name == "app"
}

// textOf is the code of a node.
func (s *goSource) textOf(node ast.Node) string {
	return s.text(node.Pos(), node.End())
}

// text is the code from a position to another.
func (s *goSource) text(from, to token.Pos) string {
	return string(s.code[s.offset(from):s.offset(to)])
}
