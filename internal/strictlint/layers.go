package strictlint

import (
	"go/ast"
	"go/types"
	"regexp"
	"slices"
	"strings"
)

// placePath reads the domain of a folder or of an import, and its layer, which the folders under it share: users of
// internal/users, orders and domain of internal/orders/domain/values.
var placePath = regexp.MustCompile(`(?:^|/)internal/([^/]+)(?:/([^/]+)(?:/.+)?)?$`)

// place is a domain, and one of its layers when it is written in layers, or another folder of it.
type place struct {
	domain, layer string
}

// placeOf is the place of a folder or of an import path, empty out of a domain.
func placeOf(path string) place {
	if match := placePath.FindStringSubmatch(path); match != nil {
		return place{domain: match[1], layer: match[2]}
	}

	return place{}
}

// layerRoles gives the role of the files of each layer; checkPure holds that of domain.
var layerRoles = map[string]role{
	"application": {name: "a use case", packages: refusing(
		"crypto/tls", "io/ioutil", "net", "os", "syscall", orbelPackage,
	)},
	"infrastructure": {
		name: "the infrastructure", packages: []string{orbelPackage},
		allowed: []string{cachePackage, databasePackage, domainPackage, nullablePackage, storePackage},
	},
	"interfaces": {name: "the layer interfaces", packages: refusing(databasePackage)},
}

// formerInterfaces is the folder that the layer interfaces had in version 2.
const formerInterfaces = "http"

// lowerLayers are the layers that each one may use in its domain.
var lowerLayers = map[string][]string{
	"application":    {"domain"},
	"infrastructure": {"domain", "application"},
	"interfaces":     {"domain", "application"},
}

// purePackages are the packages of the standard library, with those under them, that only compute: they reach neither
// the network, nor a file, nor the environment.
var purePackages = []string{
	"bytes", "cmp", "container", "context", "crypto", "encoding", "errors", "fmt", "hash", "iter", "maps", "math",
	"regexp", "slices", "sort", "strconv", "strings", "time", "unicode", "uuid",
}

// checkPure reports each package that the layer domain imports, but those that only compute: neither Orbel, nor a
// library, nor another layer.
func (w *walker) checkPure(at place, file *ast.File) {
	for _, spec := range file.Imports {
		if path := pathOf(spec); placeOf(path) != at && !isPure(path) {
			w.report(spec, "roles", path+" is refused in the domain, which only uses itself and what computes")
		}
	}
}

// isPure tells whether any domain may use the package.
func isPure(path string) bool {
	root, _, _ := strings.Cut(path, "/")

	return path != "crypto/tls" && slices.Contains(purePackages, root)
}

// checkLayers reports the import of a layer that the place may not use, of its domain or of another one: only the
// module, in the folder of the domain, uses them all.
func (w *walker) checkLayers(at place, file *ast.File) {
	for _, spec := range file.Imports {
		if to := placeOf(pathOf(spec)); to.domain != "" && !at.uses(to) {
			w.report(spec, "roles", pathOf(spec)+" is refused here: "+at.reach(to))
		}
	}
}

// uses tells whether a file may import the place.
func (at place) uses(to place) bool {
	if at.domain != to.domain {
		return to.layer != "interfaces" && to.layer != "infrastructure"
	}

	lower, isLayer := lowerLayers[at.layer]

	return !isLayer || at.layer == to.layer || slices.Contains(lower, to.layer)
}

// reach says what a file uses instead of a place that it may not import.
func (at place) reach(to place) string {
	if at.domain != to.domain {
		return "call the service or a use case of that domain"
	}

	return "this layer uses " + strings.Join(lowerLayers[at.layer], " and ") + " only"
}

// checkEntries reports each use of the entry of another domain: a domain calls the service of another one.
func (w *walker) checkEntries(file *ast.File) {
	w.checkSelectors(file, func(name string) string {
		if name = unversioned(name); slices.Contains(entryNames, name) || name == "Module" {
			return "the entry of another domain: call its service instead"
		}

		return ""
	})
}

// versionSuffix ends the name of what a later version of the API adds to a domain: RoutesV2, ResponseV2.
var versionSuffix = regexp.MustCompile(`V[1-9][0-9]*$`)

// unversioned is the name of a part of a domain, whatever the version of the API that it serves: Routes of RoutesV2.
func unversioned(name string) string {
	return versionSuffix.ReplaceAllString(name, "")
}

// bootstrapPath is the folder that starts the API, and that of its technical middlewares.
var bootstrapPath = regexp.MustCompile(`(?:^|/)bootstrap(?:/middleware)?$`)

// bootstrap is the role of the files that start the API.
var bootstrap = role{name: "the start of the API", packages: refusing(databasePackage, storePackage)}

// checkBootstrap reports what the start of the API uses of a domain beside its routes without a
// version.
func (w *walker) checkBootstrap(file *ast.File) {
	w.checkImports(bootstrap, file)
	w.checkDotImports(file)

	for _, spec := range file.Imports {
		if placeOf(pathOf(spec)).layer != "" {
			w.report(spec, "roles", pathOf(spec)+" is refused in "+bootstrap.name+": Orbel finds the module of the domain")
		}
	}

	w.checkSelectors(file, func(name string) string {
		if name == "Webhooks" {
			return ""
		}

		return "refused in " + bootstrap.name + ": it takes the Webhooks of a domain only, as Orbel finds its routes"
	})
}

// checkSeed reports what a seed uses of a domain beside its service, its params and its model.
func (w *walker) checkSeed(file *ast.File) {
	w.checkDotImports(file)
	w.checkLayers(place{}, file)
	w.checkEntries(file)
}

// checkSelectors reports each name of a domain, such as orders.NewResponse, for which refusal gives a reason.
func (w *walker) checkSelectors(file *ast.File, refusal func(name string) string) {
	domains := importedDomains(file)

	for node := range ast.Preorder(file) {
		if selector, ok := node.(*ast.SelectorExpr); ok && isOneOf(domains, selector.X) {
			w.checkSelector(selector, refusal(selector.Sel.Name))
		}
	}
}

func (w *walker) checkSelector(selector *ast.SelectorExpr, reason string) {
	if reason != "" {
		w.report(selector, "roles", types.ExprString(selector)+" is "+reason)
	}
}

// isOneOf tells whether the expression is one of the names.
func isOneOf(names []string, expression ast.Expr) bool {
	name, ok := expression.(*ast.Ident)

	return ok && slices.Contains(names, name.Name)
}

// importedDomains are the names that the file gives to the domains it imports.
func importedDomains(file *ast.File) []string {
	var names []string

	for _, spec := range file.Imports {
		if at := placeOf(pathOf(spec)); at.domain != "" && at.layer == "" {
			names = append(names, importName(spec, at.domain))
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

// checkShared reports each method that changes a field of its receiver: the requests share a service, a handler and a
// use case, so what one of them wrote there would leak into the next.
func (w *walker) checkShared(file *ast.File) {
	for _, declaration := range file.Decls {
		if method, ok := declaration.(*ast.FuncDecl); ok && method.Recv != nil && method.Body != nil {
			w.checkMethod(method)
		}
	}
}

func (w *walker) checkMethod(method *ast.FuncDecl) {
	names := method.Recv.List[0].Names
	if len(names) == 0 {
		return
	}

	for node := range ast.Preorder(method.Body) {
		for _, changed := range changedBy(node) {
			w.checkChange(changed, names[0].Name)
		}
	}
}

// checkChange reports a write to a field of the receiver; the name of the receiver itself is a variable.
func (w *walker) checkChange(changed ast.Expr, receiver string) {
	if _, isVariable := changed.(*ast.Ident); !isVariable && rootOf(changed) == receiver {
		w.report(changed, "roles", types.ExprString(changed)+" is shared by the requests: never change it")
	}
}

// changedBy are the expressions that a statement writes to.
func changedBy(node ast.Node) []ast.Expr {
	switch node := node.(type) {
	case *ast.AssignStmt:
		return node.Lhs
	case *ast.IncDecStmt:
		return []ast.Expr{node.X}
	}

	return nil
}

// rootOf is the name that an expression starts with: s of s.users[id].Name.
func rootOf(expression ast.Expr) string {
	switch expression := ast.Unparen(expression).(type) {
	case *ast.SelectorExpr:
		return rootOf(expression.X)
	case *ast.IndexExpr:
		return rootOf(expression.X)
	case *ast.StarExpr:
		return rootOf(expression.X)
	case *ast.Ident:
		return expression.Name
	}

	return ""
}
