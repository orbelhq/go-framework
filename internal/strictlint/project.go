package strictlint

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// listedPackage is a package of the build as go list prints it: one of the project, or one that it depends on, whose
// types are in the file Export.
type listedPackage struct {
	Dir, ImportPath, Export string
	Standard, DepOnly       bool
	GoFiles, Imports        []string
	Module                  struct{ Dir string }
}

// typedPackage is a package of the project with what its names mean.
type typedPackage struct {
	listedPackage

	info *types.Info
}

// typedFile is a file of the project, by its whole name.
type typedFile struct {
	*typedPackage

	name   string
	syntax *ast.File
}

// project holds the types of a project: those of its packages come from their source, and those of the others from what
// the compiler exports.
type project struct {
	files    *token.FileSet
	listed   map[string]listedPackage
	sources  []typedFile
	known    map[string]*types.Package
	exported types.Importer
	findings []Finding
}

// CheckTables returns each use of the tables, in the project of the folder, by a file whose role does not open them. It
// reads what each expression is: no name, no file and no type between the two hides a table.
func CheckTables(ctx context.Context, root string) ([]Finding, error) {
	listed, err := listProject(ctx, root)
	p := &project{files: token.NewFileSet(), listed: map[string]listedPackage{}, known: map[string]*types.Package{}}
	p.exported = importer.ForCompiler(p.files, "gc", p.export)

	for _, next := range listed {
		p.add(next)
	}

	newTableCheck(p).run()
	slices.SortStableFunc(p.findings, byFile)

	return p.findings, err
}

// listProject lists the packages of the project and all they depend on, each one after those that it imports. A package
// that does not compile is listed too.
func listProject(ctx context.Context, root string) ([]listedPackage, error) {
	process := exec.CommandContext(ctx, "go", "list", "-e", "-deps", "-export",
		"-json=Dir,ImportPath,Export,Standard,DepOnly,GoFiles,Imports,Module", "./...")
	process.Dir = root

	output, err := process.Output()
	if err != nil {
		return nil, fmt.Errorf("list the packages of the project: %w", err)
	}

	var listed []listedPackage

	for packages := json.NewDecoder(strings.NewReader(string(output))); packages.More(); {
		var next listedPackage

		err = errors.Join(err, packages.Decode(&next))
		listed = append(listed, next)
	}

	return listed, err
}

// export opens the types of a package out of the project.
func (p *project) export(path string) (io.ReadCloser, error) {
	return os.Open(p.listed[path].Export)
}

// Import is the package of the path, for those that import it.
func (p *project) Import(path string) (*types.Package, error) {
	if known, ok := p.known[path]; ok {
		return known, nil
	}

	return p.exported.Import(path)
}

// add adds a listed package, and reads its source when it is of the project.
func (p *project) add(next listedPackage) {
	p.listed[next.ImportPath] = next

	if next.DepOnly {
		return
	}

	read := &typedPackage{listedPackage: next, info: &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
		Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{},
	}}

	if err := p.read(read); err != nil {
		p.report(token.Position{Filename: next.Dir}, "this package does not compile, so its tables are not checked: "+
			err.Error())
	}
}

// read reads the files of the package, and what their names mean.
func (p *project) read(read *typedPackage) error {
	sources, err := p.parse(read)
	if err != nil {
		return err
	}

	files := make([]*ast.File, len(sources))
	for at, source := range sources {
		files[at] = source.syntax
	}

	config := types.Config{Importer: p, Error: func(error) {}}

	p.known[read.ImportPath], err = config.Check(read.ImportPath, p.files, files, read.info)
	if err == nil {
		p.sources = append(p.sources, sources...)
	}

	return err
}

// parse reads the syntax of each file of the package.
func (p *project) parse(read *typedPackage) ([]typedFile, error) {
	var err error

	sources := make([]typedFile, len(read.GoFiles))

	for at, name := range read.GoFiles {
		path := filepath.Join(read.Dir, name)
		file, parseErr := parser.ParseFile(p.files, path, nil, parser.SkipObjectResolution)
		err = errors.Join(err, parseErr)
		sources[at] = typedFile{read, path, file}
	}

	return sources, err
}

func (p *project) report(at token.Position, message string) {
	p.findings = append(p.findings, Finding{Position: at, Rule: "roles", Message: message})
}

// byFile orders the findings by file, then by their place there.
func byFile(a, b Finding) int {
	return cmp.Or(strings.Compare(a.Position.Filename, b.Position.Filename), byPosition(a, b))
}
