package console

import (
	"fmt"
	"path/filepath"
)

// writeAll writes the domain, its routes and its version, once every change is known to be possible.
func (p project) writeAll(d domain) ([]string, error) {
	changes, err := p.versionWithDomain(d)
	if err != nil {
		return nil, err
	}

	return p.writeFiles(d, changes)
}

// writeFiles writes the domain, then its routes and the changes of its version, and tells the files it created.
func (p project) writeFiles(d domain, changes []change) ([]string, error) {
	files, err := p.writeDomain(d)
	if err != nil {
		return files, err
	}

	return append(files, d.routesFile()), p.writeRoutes(d, changes)
}

// routesFile is the file of the routes of the domain, named after its package: routes/orderitems.go.
func (d domain) routesFile() string {
	return filepath.Join("routes", d.Package+".go")
}

// testFile is the test of the domain, in a package of its own: tests/feature/orderitems/orderitems_test.go. The tests
// of two domains with the same fields are alike, which dupl refuses in one package.
func (d domain) testFile() string {
	return filepath.Join("tests", "feature", d.Package, d.Package+"_test.go")
}

// versionWithDomain is the code of routes/api.go when the version is new, and of the version of the domain with the
// routes of the domain, made before any file is written: the domain must be new, and the version must take it.
func (p project) versionWithDomain(d domain) ([]change, error) {
	if taken := p.taken(filepath.Join("internal", d.Package), d.routesFile(), d.testFile()); taken != "" {
		return nil, fmt.Errorf("%s already exists", taken)
	}

	return p.versionChanges(d)
}

// versionChanges is the code of routes/api.go when the version is new, then of the version with the routes of the
// domain.
func (p project) versionChanges(d domain) ([]change, error) {
	file := versionRoutesFile(d.Version)

	source, registered, err := p.versionSource(file, d.Version)
	if err != nil {
		return nil, err
	}

	code, err := registeredCode(source, d)
	if err != nil {
		return nil, err
	}

	return append(registered, change{file, code}), nil
}

// registeredCode is the code of the version with the routes of the domain added.
func registeredCode(source *goSource, d domain) ([]byte, error) {
	if err := source.register(d); err != nil {
		return nil, err
	}

	return source.source()
}

// writeRoutes writes routes/api.go, the version that lists the routes of the domain, then their file: a failure
// between two leaves a project that does not build, with the missing function named by the compiler, rather than a
// version or routes that nothing serves.
func (p project) writeRoutes(d domain, changes []change) error {
	if err := p.writeChanges(changes); err != nil {
		return err
	}

	return p.render(d, "routes", d.routesFile())
}

// writeChanges writes each file with its code, in order, up to the first that fails.
func (p project) writeChanges(changes []change) error {
	var err error

	for i := 0; err == nil && i < len(changes); i++ {
		err = p.root.WriteFile(changes[i].file, changes[i].code, sourceFile)
	}

	return err
}

// register adds the routes of the domain to its version: a line at the end of the list v<N>Routes, or, in a file
// written before the list, a call at the end of the function V<N>.
func (s *goSource) register(d domain) error {
	if list := s.list(domainList(d.Version)); list != nil {
		s.appendElement(list, d.Routes)

		return nil
	}

	return s.appendToFunction(versionFunction(d.Version), d.Routes+"(r, app)")
}

// domainList is the name of the list of the routes of the domains of the version: v1Routes.
func domainList(version int) string {
	return fmt.Sprintf("v%dRoutes", version)
}

// versionRoutesFile is the file of the routes of the version: routes/v1.go.
func versionRoutesFile(version int) string {
	return fmt.Sprintf("routes/v%d.go", version)
}

// versionFunction is the name of the function of the version: V1.
func versionFunction(version int) string {
	return fmt.Sprintf("V%d", version)
}

// change is the code that a file of the project takes.
type change struct {
	file string
	code []byte
}
