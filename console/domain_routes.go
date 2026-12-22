package console

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
)

// writeAll writes the domain, then the version with its routes, once every change is known to be possible.
func (p project) writeAll(d domain) ([]string, error) {
	changes, err := p.versionWithDomain(d)
	if err != nil {
		return nil, err
	}

	files, err := p.writeDomain(d)
	if err != nil {
		return nil, err
	}

	return files, p.writeChanges(changes)
}

// versionWithDomain is the code of routes/api.go when the version is new, and of the version of the domain with the
// routes of the domain, made before any file is written: the domain must be new, and the version must take it.
func (p project) versionWithDomain(d domain) ([]change, error) {
	paths := []string{filepath.Join("internal", d.Package), testFile(d)}

	if i := slices.IndexFunc(paths, p.exists); i >= 0 {
		return nil, fmt.Errorf("%s already exists", paths[i])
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
	if err := source.addRoutes(d); err != nil {
		return nil, err
	}

	return source.source()
}

// addRoutes adds the function of the routes of the domain at the end of the file, with the import of the domain, and
// registers it in the version.
func (s *goSource) addRoutes(d domain) error {
	if s.function(d.Routes) != nil {
		return fmt.Errorf("%s has func %s already", s.name, d.Routes)
	}

	routes, err := fill(d, "routes")
	s.addImport(d.Module + "/internal/" + d.Package)
	s.insert(s.file.FileEnd, "\n"+string(routes))

	return cmp.Or(err, s.register(d))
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
