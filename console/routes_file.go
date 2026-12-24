package console

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"strconv"
)

// apiFile is the only file of routes of a project: the domains of each version.
const apiFile = "bootstrap/routes.go"

// readRoutes reads and parses bootstrap/routes.go.
func (p project) readRoutes() (*goSource, error) {
	return p.readGo(apiFile)
}

// readGo reads and parses a Go file of the project.
func (p project) readGo(name string) (*goSource, error) {
	code, err := p.root.ReadFile(name)
	if err != nil {
		return nil, err
	}

	return parseGo(name, code)
}

// registered is bootstrap/routes.go with the routes of the resource in its version.
func (p project) registered(wanted resource) (change, error) {
	source, err := p.readRoutes()
	if err != nil {
		return change{}, err
	}

	source.importPackage(wanted.Module, wanted.folder())

	if err := source.addDomain(wanted.Version, wanted.Package+".Routes(app)"); err != nil {
		return change{}, err
	}

	return source.change()
}

// addDomain adds a domain at the end of a version, app.Version(1, users.Routes(app)), or the version itself.
func (s *goSource) addDomain(version int, routes string) error {
	calls := s.appCalls("Version", version)
	if len(calls) == 0 {
		return s.addVersion(version, routes)
	}

	return s.addArgument(calls[0], routes)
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

// addVersion adds app.Version(n, routes) after the last version, and after its deprecation.
func (s *goSource) addVersion(version int, routes string) error {
	last := s.lastVersion()
	if last == 0 {
		return errors.New(apiFile + " has no app.Version(1, users.Routes(app)) line")
	}

	end := s.appCalls("Version", last)[0].End()
	for _, deprecation := range s.appCalls("Deprecate", last) {
		end = max(end, deprecation.End())
	}

	s.insert(end, fmt.Sprintf("\n\tapp.Version(%d, %s)", version, routes))

	return nil
}

// lastVersion is the highest n of the app.Version(n, ...) of bootstrap/routes.go, 0 when there is none.
func (s *goSource) lastVersion() int {
	last := 0

	for _, call := range s.appCalls("Version", 0) {
		last = max(last, integerOf(call.Args[0]))
	}

	return last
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

// text is the code from a position to another.
func (s *goSource) text(from, to token.Pos) string {
	return string(s.code[s.offset(from):s.offset(to)])
}
