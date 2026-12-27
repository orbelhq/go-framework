package strictlint

import (
	"go/ast"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/v3/internal/noun"
)

// The packages that a role may refuse.
const (
	httpPackage     = "net/http"
	orbelPackage    = "github.com/orbelhq/go-framework/v3"
	sqlPackage      = "database/sql"
	databasePackage = orbelPackage + "/database"
	storePackage    = orbelPackage + "/store"
	cachePackage    = orbelPackage + "/cache"
	domainPackage   = orbelPackage + "/domain"
	nullablePackage = orbelPackage + "/nullable"
)

// role is what a file of a domain never uses: the packages it never imports, nor those under them but the allowed ones,
// and the names of the other files of the domain.
type role struct {
	name     string
	packages []string
	names    []string
	allowed  []string
}

// refuses tells whether a file of the role may not import the package. A driver without a name only registers itself.
func (r role) refuses(spec *ast.ImportSpec) bool {
	path := pathOf(spec)

	if isUnder(path, libraries) && spec.Name != nil && spec.Name.Name == "_" {
		return false
	}

	return isUnder(path, r.packages) && !isUnder(path, r.allowed)
}

// isUnder tells whether the path is one of the packages, or in the folder of one.
func isUnder(path string, packages []string) bool {
	return slices.ContainsFunc(packages, func(parent string) bool {
		return path == parent || strings.HasPrefix(path, parent+"/")
	})
}

// The names of each file of a domain, as every domain declares them.
var (
	entryNames   = []string{"Handler", "NewHandler", "Response", "NewResponse", "Routes"}
	serviceNames = []string{"Service", "NewService"}
)

// refusing are the packages that a role which opens no table refuses: these ones, and those that reach a database.
func refusing(packages ...string) []string {
	return slices.Concat(packages, []string{sqlPackage}, libraries)
}

// roles gives the role of each file of a domain, by its name; the file of the model bears the name of the model. A file
// of another name, such as the client of another API, has a rule for the tables only: see CheckTables.
var roles = map[string]role{
	"routes.go":  {name: "the routes", packages: refusing(httpPackage, databasePackage)},
	"handler.go": {name: "the handler", packages: refusing(databasePackage)},
	"module.go":  {name: "the module", packages: refusing(databasePackage)},
	"jobs.go":    {name: "the jobs", packages: refusing(httpPackage, databasePackage), names: entryNames},
	"params.go": {
		name: "the params", packages: refusing(httpPackage, databasePackage, storePackage), names: inner,
	},
	"response.go": {
		name: "the response", packages: refusing(httpPackage, databasePackage), names: serviceNames,
	},
	"service.go": {
		name: "the service", packages: []string{httpPackage, orbelPackage}, names: entryNames,
		allowed: []string{cachePackage, databasePackage, domainPackage, nullablePackage, storePackage},
	},
}

// model is the role of the file of the model.
var model = role{
	name: "the model", packages: refusing(httpPackage, orbelPackage), names: inner,
	allowed: []string{domainPackage, nullablePackage},
}

// inner are the names that neither the params nor the model know.
var inner = slices.Concat(entryNames, serviceNames)

// roleOf is the role of a file of a domain, by its name and its place.
func roleOf(at place, name string) role {
	if at.layer != "" {
		return layerRoles[at.layer]
	}

	if singular := noun.Singular(at.domain); singular != at.domain && name == singular+".go" {
		return model
	}

	return roles[name]
}

// checkRole reports what the file of a project uses against its role: a package, a name of another file of the domain,
// another layer, the entry of another domain, or a field of what the requests share.
func (w *walker) checkRole(file *ast.File) {
	folder, name := path.Split(filepath.ToSlash(w.files.Position(file.Package).Filename))
	folder = strings.TrimSuffix(folder, "/")

	if strings.HasSuffix(name, "_test.go") {
		return
	}

	if at := placeOf(folder); at.domain != "" {
		w.checkDomainFile(file, at, name)
	}

	switch {
	case bootstrapPath.MatchString(folder):
		w.checkBootstrap(file)
	case strings.HasSuffix(folder, "database/seeds"):
		w.checkSeed(file)
	}
}

func (w *walker) checkDomainFile(file *ast.File, at place, name string) {
	if at.layer == "domain" {
		w.checkPure(at, file)

		return
	}

	w.checkFolder(at, file)
	w.checkDotImports(file)

	kept := roleOf(at, name)
	w.checkImports(kept, file)
	w.checkNames(kept, file)
	w.checkLayers(at, file)
	w.checkEntries(file)

	if slices.Contains(sharedFiles, name) || slices.Contains(sharedLayers, at.layer) {
		w.checkShared(file)
	}
}

// checkFolder reports the former folder of the layer interfaces, which no rule of the layers reads.
func (w *walker) checkFolder(at place, file *ast.File) {
	if at.layer == formerInterfaces {
		w.report(file.Name, "roles", "the folder http of a domain is its layer interfaces: rename it to interfaces")
	}
}

// The files and the layers whose values answer every request.
var (
	sharedFiles  = []string{"handler.go", "service.go"}
	sharedLayers = []string{"application", "interfaces"}
)

// checkImports reports each package that the role refuses.
func (w *walker) checkImports(kept role, file *ast.File) {
	for _, spec := range file.Imports {
		if kept.refuses(spec) {
			w.report(spec, "roles", pathOf(spec)+" is refused in "+kept.name)
		}
	}
}

// checkDotImports reports the import of a domain that hides where its names come from.
func (w *walker) checkDotImports(file *ast.File) {
	for _, spec := range file.Imports {
		if spec.Name != nil && spec.Name.Name == "." && placeOf(pathOf(spec)).domain != "" {
			w.report(spec, "roles", pathOf(spec)+" is refused under the name .: its names must say their domain")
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

// pathOf is the path that an import names.
func pathOf(spec *ast.ImportSpec) string {
	return strings.Trim(spec.Path.Value, "`\"")
}
