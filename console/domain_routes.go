package console

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"path/filepath"
)

// writeAll writes the domain, then lists its routes in its version, once every change is known to be possible.
func (p project) writeAll(d domain) ([]string, error) {
	listing, err := p.versionWithDomain(d)
	if err != nil {
		return nil, err
	}

	files, err := p.writeDomain(d)
	if err != nil {
		return files, err
	}

	return files, p.root.WriteFile(listing.file, listing.code, sourceFile)
}

// testFile is the test of the domain, in a package of its own: tests/feature/orderitems/orderitems_test.go. The tests
// of two domains with the same fields are alike, which dupl refuses in one package.
func (d domain) testFile() string {
	return filepath.Join("tests", "feature", d.Package, d.Package+"_test.go")
}

// versionWithDomain is the file that lists the domains of the version, with the routes of the domain, made before any
// file is written: the domain must be new, and the version must take it.
func (p project) versionWithDomain(d domain) (change, error) {
	if taken := p.taken(filepath.Join("internal", d.Package), d.testFile()); taken != "" {
		return change{}, fmt.Errorf("%s already exists", taken)
	}

	return p.listing(d)
}

// listing is the file that lists the domains of the version, with the routes of the domain.
func (p project) listing(d domain) (change, error) {
	source, err := p.readSource(p.listingFile(d.Version))
	if err != nil {
		return change{}, err
	}

	if err := source.register(d); err != nil {
		return change{}, err
	}

	code, err := source.source()

	return change{source.name, code}, err
}

// listingFile is the file that lists the domains of the version: routes/api.go, or the file of the version,
// routes/v1.go, in a project started before 1.2.
func (p project) listingFile(version int) string {
	if file := versionRoutesFile(version); p.exists(file) {
		return file
	}

	return apiFile
}

// writeChanges writes each file with its code, in order, up to the first that fails.
func (p project) writeChanges(changes []change) error {
	var err error

	for i := 0; err == nil && i < len(changes); i++ {
		err = p.root.WriteFile(changes[i].file, changes[i].code, sourceFile)
	}

	return err
}

// register imports the domain and adds its routes to its version: a line at the end of the list of the version, or a
// new version.
func (s *goSource) register(d domain) error {
	s.importDomain(d)

	if list := s.versionList(d.Version); list != nil {
		s.appendElement(list, d.Routes)

		return nil
	}

	return s.registerWithoutList(d)
}

// registerWithoutList adds a version to routes/api.go with the routes of the domain, or, in the file of a version
// written before the lists, a call at the end of the function V<N>.
func (s *goSource) registerWithoutList(d domain) error {
	if s.name == apiFile {
		return s.addVersion(d.Version, "\n\t"+d.Routes+",\n")
	}

	return s.appendToFunction(versionFunction(d.Version), d.Routes+"(r, app)")
}

// addVersion adds app.Version(2, v2...) after the last version of routes/api.go, and the list v2 with these elements
// after the list v1, or at the end of the file.
func (s *goSource) addVersion(version int, elements string) error {
	name := versionList(version)

	if err := s.declareVersion(version, name+"..."); err != nil {
		return err
	}

	s.insert(s.afterList(version-1), fmt.Sprintf("\n\n// %s is version %d of the API, served under /%s: the routes of "+
		"each domain, one line each.\nvar %s = []func(r *orbel.Router, app *orbel.App){%s}",
		name, version, name, name, elements))

	return nil
}

// afterList is the end of the list of the version, or of the last declaration when the version has no list.
func (s *goSource) afterList(version int) token.Pos {
	if _, decl := s.variable(versionList(version)); decl != nil {
		return decl.End()
	}

	return s.file.Decls[len(s.file.Decls)-1].End()
}

// declareVersion adds app.Version(n, routes) after the last version of routes/api.go.
func (s *goSource) declareVersion(version int, routes string) error {
	last, err := s.lastDeclared(version)
	if err != nil {
		return err
	}

	s.insert(last.End(), fmt.Sprintf("\n\tapp.Version(%d, %s)", version, routes))

	return nil
}

// lastDeclared is the last app.Version(...) of routes/api.go, which must not declare this version already.
func (s *goSource) lastDeclared(version int) (ast.Stmt, error) {
	if len(s.appCalls("Version", version)) > 0 {
		return nil, fmt.Errorf("routes/api.go declares version %d without the list %s", version, versionList(version))
	}

	versions := s.appCalls("Version", 0)
	if len(versions) == 0 {
		return nil, errors.New("routes/api.go has no app.Version(...) line")
	}

	return versions[len(versions)-1], nil
}

// versionList is the name of the list of the domains of the version in routes/api.go: v1.
func versionList(version int) string {
	return fmt.Sprintf("v%d", version)
}

// domainList is the name of the list of the domains of the version in its own file, before 1.2: v1Routes.
func domainList(version int) string {
	return fmt.Sprintf("v%dRoutes", version)
}

// versionRoutesFile is the file of the version in a project started before 1.2: routes/v1.go.
func versionRoutesFile(version int) string {
	return fmt.Sprintf("routes/v%d.go", version)
}

// versionFunction is the name of the function of the version in its own file, before 1.2: V1.
func versionFunction(version int) string {
	return fmt.Sprintf("V%d", version)
}

// change is the code that a file of the project takes.
type change struct {
	file string
	code []byte
}
