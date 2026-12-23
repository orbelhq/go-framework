package strictlint

import (
	"go/ast"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/v2/internal/noun"
)

// The packages that a role may refuse.
const (
	httpPackage     = "net/http"
	orbelPackage    = "github.com/orbelhq/go-framework/v2"
	sqlPackage      = "database/sql"
	databasePackage = orbelPackage + "/database"
	storePackage    = orbelPackage + "/store"
)

// domainPath reads the domain of a folder or of an import: users of internal/users.
var domainPath = regexp.MustCompile(`(?:^|/)internal/([^/]+)$`)

// role is what a file of a domain never uses: the packages it never imports, and the names of the other files of the
// domain.
type role struct {
	name     string
	packages []string
	names    []string
}

// The names of each file of a domain, as every domain declares them.
var (
	entryNames   = []string{"Handler", "NewHandler", "Response", "NewResponse", "Routes"}
	serviceNames = []string{"Service", "NewService"}
)

// roles gives the role of each file of a domain, by its name; the file of the model bears the name of the model. A file
// of another name, such as the client of another API, has no rule.
var roles = map[string]role{
	"routes.go":   {"the routes", []string{httpPackage, sqlPackage, databasePackage}, nil},
	"handler.go":  {"the handler", []string{sqlPackage, databasePackage}, nil},
	"params.go":   {"the params", []string{httpPackage, sqlPackage, databasePackage, storePackage}, inner},
	"response.go": {"the response", []string{httpPackage, sqlPackage, databasePackage}, serviceNames},
	"service.go":  {"the service", []string{httpPackage, orbelPackage}, entryNames},
}

// model is the role of the file of the model.
var model = role{"the model", []string{httpPackage, orbelPackage, sqlPackage, databasePackage, storePackage}, inner}

// inner are the names that neither the params nor the model know.
var inner = slices.Concat(entryNames, serviceNames)

// roleOf is the role of a file, by its path, and its domain; a test and a file out of a domain have none.
func roleOf(path string) (role, string) {
	folder, name := filepath.Split(filepath.ToSlash(path))

	domain := domainOf(strings.TrimSuffix(folder, "/"))
	if domain == "" {
		return role{}, ""
	}

	if singular := noun.Singular(domain); singular != domain && name == singular+".go" {
		return model, domain
	}

	return roles[name], domain
}

// domainOf is the domain of a folder or of an import path, "" for another one.
func domainOf(path string) string {
	if match := domainPath.FindStringSubmatch(path); match != nil {
		return match[1]
	}

	return ""
}

// checkRole reports what the file of a domain uses against its role: a package, a name of another file of the domain,
// or the entry of another domain.
func (w *walker) checkRole(file *ast.File) {
	path := w.files.Position(file.Package).Filename

	kept, domain := roleOf(path)
	if domain == "" || strings.HasSuffix(path, "_test.go") {
		return
	}

	w.checkImports(kept, file)
	w.checkNames(kept, file)
	w.checkOtherDomains(file)
}

// checkImports reports each package that the role refuses.
func (w *walker) checkImports(kept role, file *ast.File) {
	for _, spec := range file.Imports {
		if slices.Contains(kept.packages, pathOf(spec)) {
			w.report(spec, "roles", pathOf(spec)+" is refused in "+kept.name)
		}
	}
}

// checkNames reports each name of another file of the domain that the role refuses. The name after a dot belongs to
// another package or to a value.
func (w *walker) checkNames(kept role, file *ast.File) {
	selected := map[*ast.Ident]bool{}

	for node := range ast.Preorder(file) {
		switch node := node.(type) {
		case *ast.SelectorExpr:
			selected[node.Sel] = true
		case *ast.Ident:
			w.checkOwnName(kept, node, selected[node])
		}
	}
}

func (w *walker) checkOwnName(kept role, name *ast.Ident, selected bool) {
	if !selected && slices.Contains(kept.names, name.Name) {
		w.report(name, "roles", name.Name+" is refused in "+kept.name)
	}
}

// checkOtherDomains reports each use of the entry of another domain: a domain calls the service of another one.
func (w *walker) checkOtherDomains(file *ast.File) {
	domains := importedDomains(file)

	for node := range ast.Preorder(file) {
		if selector, ok := node.(*ast.SelectorExpr); ok {
			w.checkOtherDomain(selector, domains)
		}
	}
}

func (w *walker) checkOtherDomain(selector *ast.SelectorExpr, domains []string) {
	owner, ok := selector.X.(*ast.Ident)
	if !ok || !slices.Contains(domains, owner.Name) || !slices.Contains(entryNames, selector.Sel.Name) {
		return
	}

	w.report(selector, "roles", owner.Name+"."+selector.Sel.Name+
		" is the entry of another domain: call its service instead")
}

// importedDomains are the names that the file gives to the domains it imports.
func importedDomains(file *ast.File) []string {
	var names []string

	for _, spec := range file.Imports {
		if domain := domainOf(pathOf(spec)); domain != "" {
			names = append(names, importName(spec, domain))
		}
	}

	return names
}

// importName is the name that the file gives to an import.
func importName(spec *ast.ImportSpec, name string) string {
	if spec.Name != nil {
		return spec.Name.Name
	}

	return name
}

// pathOf is the path that an import names.
func pathOf(spec *ast.ImportSpec) string {
	return strings.Trim(spec.Path.Value, "`\"")
}
