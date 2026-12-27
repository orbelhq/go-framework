// Package domains finds the domains of a project, the folders of internal/, and writes the file that gives them to the
// API: bootstrap/domains_gen.go. It reads the source, so it works on a project that does not compile yet.
package domains

import (
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// folder holds the domains of a project, a folder each.
const folder = "internal"

// Domain is a folder of internal/ that answers requests.
type Domain struct {
	Folder  string
	Package string
	// Entries are the functions that give its routes, by the version from which each one answers: Routes, ModuleV2.
	Entries map[int]string
	// hasWebhooks tells whether it gives routes without a version, which bootstrap/app.go mounts.
	hasWebhooks bool
}

// find reads the domains of the project, in the order of their names, and returns every mistake in one error.
func find(project fs.FS) ([]Domain, error) {
	folders, err := fs.ReadDir(project, folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	var found []Domain

	for _, entry := range folders {
		if entry.IsDir() && !isIgnored(entry.Name()) {
			domain, readErr := read(project, entry.Name())
			found, err = append(found, domain), errors.Join(err, readErr)
		}
	}

	return slices.DeleteFunc(found, func(d Domain) bool { return len(d.Entries) == 0 }), err
}

// isIgnored tells whether the go command leaves the folder out of the packages of the project.
func isIgnored(name string) bool {
	return name == "testdata" || strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".")
}

// read reads the entries at the root of a domain.
func read(project fs.FS, name string) (Domain, error) {
	domain := Domain{Folder: name, Entries: map[int]string{}}

	files, err := fs.Glob(project, path.Join(folder, name, "*.go"))
	for _, file := range files {
		err = errors.Join(err, domain.addFile(project, file))
	}

	if err == nil && len(domain.Entries) == 0 && !domain.hasWebhooks {
		err = refuseSilent(project, name)
	}

	return domain, err
}

// addFile adds the entries that a file of the domain declares, none for a test.
func (d *Domain) addFile(project fs.FS, name string) error {
	if strings.HasSuffix(name, "_test.go") {
		return nil
	}

	code, err := fs.ReadFile(project, name)
	if err != nil {
		return err
	}

	file, err := parser.ParseFile(token.NewFileSet(), name, code, parser.SkipObjectResolution)
	if err != nil {
		return err
	}

	d.Package = file.Name.Name

	return d.addFunctions(file)
}

// addFunctions adds the entries among the functions of the file.
func (d *Domain) addFunctions(file *ast.File) error {
	var err error

	for _, declared := range file.Decls {
		name := functionName(declared)
		d.hasWebhooks = d.hasWebhooks || name == "Webhooks"
		err = errors.Join(err, d.addEntry(name))
	}

	return err
}

// functionName is the name of a function, empty for a method and for any other declaration.
func functionName(declared ast.Decl) string {
	function, ok := declared.(*ast.FuncDecl)
	if !ok || function.Recv != nil {
		return ""
	}

	return function.Name.Name
}

// entryName is the name of an entry, and its version when it is not the first one: Routes, RoutesV2, ModuleV2.
var entryName = regexp.MustCompile(`^(Routes|Module)(?:V([0-9]+))?$`)

// addEntry adds the function when its name is that of an entry. The module of a version answers in place of its routes,
// that it gives itself.
func (d *Domain) addEntry(name string) error {
	match := entryName.FindStringSubmatch(name)
	if match == nil {
		return nil
	}

	if match[2] == "1" || strings.HasPrefix(match[2], "0") {
		return fmt.Errorf("%s.%s has no version: write %[3]sV2, or %[3]s for the first one", d.Package, name, match[1])
	}

	version, _ := strconv.Atoi(cmp.Or(match[2], "1"))
	if d.Entries[version] == name {
		return fmt.Errorf("%s declares %s twice", path.Join(folder, d.Folder), name)
	}

	d.keep(version, name)

	return nil
}

// keep holds the entry of a version, unless it is the routes of a module.
func (d *Domain) keep(version int, name string) {
	if d.Entries[version] == "" || strings.HasPrefix(name, "Module") {
		d.Entries[version] = name
	}
}

// refuseSilent refuses a domain without an entry that has handlers, or their layer interfaces: it would answer nobody.
func refuseSilent(project fs.FS, name string) error {
	root := path.Join(folder, name)

	return fs.WalkDir(project, root, func(file string, _ fs.DirEntry, err error) error {
		switch path.Base(file) {
		case "handler.go", "interfaces":
			return cmp.Or(err, fmt.Errorf("%s answers nobody: write func Routes in %s/routes.go, or func Module in "+
				"%s/module.go", file, root, root))
		case "testdata":
			return fs.SkipDir
		}

		return err
	})
}

// ModulePath is the path of the Go module of the project, read from its go.mod.
func ModulePath(project fs.FS) (string, error) {
	content, err := fs.ReadFile(project, "go.mod")
	if err != nil {
		return "", err
	}

	for line := range strings.Lines(string(content)) {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			name, _, _ = strings.Cut(name, "//")

			return strings.Trim(strings.TrimSpace(name), `"`), nil
		}
	}

	return "", errors.New("go.mod names no module")
}

// versions are the versions of the entries of the domain, in their order.
func (d Domain) versions() []int {
	return slices.Sorted(maps.Keys(d.Entries))
}
