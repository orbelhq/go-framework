package strictlint

import (
	"cmp"
	"go/ast"
	"go/types"
	"slices"
	"strings"
)

// The packages that reach the storage of the API.
const (
	sqlPackage      = "database/sql"
	databasePackage = "github.com/orbelhq/go-framework/database"
	storePackage    = "github.com/orbelhq/go-framework/store"
)

// refusedStorage are the packages of the storage that a layer never imports. The interface and application layers keep
// store for the types that they exchange, such as store.Page. infrastructure imports them all.
var refusedStorage = map[string][]string{
	"interfaces":  {sqlPackage, databasePackage},
	"application": {sqlPackage, databasePackage},
	"domain":      {sqlPackage, databasePackage, storePackage},
}

// checkStorage reports each use of the storage by a layer other than infrastructure: the import of a package that
// opens or queries a database, and a table built with store.NewTable. A test prepares the storage that it needs.
func (w *walker) checkStorage(file *ast.File) {
	name := w.files.Position(file.Package).Filename
	from := placeOf(folderOf(name))

	if refusedStorage[from.layer] == nil || strings.HasSuffix(name, "_test.go") {
		return
	}

	w.checkStorageImports(from, file)
	w.checkTables(from, file)
}

// checkStorageImports reports each import of a package that the layer refuses.
func (w *walker) checkStorageImports(from place, file *ast.File) {
	for _, spec := range file.Imports {
		w.checkStorageImport(from, spec)
	}
}

func (w *walker) checkStorageImport(from place, spec *ast.ImportSpec) {
	if path := pathOf(spec); slices.Contains(refusedStorage[from.layer], path) {
		w.report(spec, "layers", path+" is refused in "+from.layer+": the storage belongs to infrastructure")
	}
}

// checkTables reports each store.NewTable of the file.
func (w *walker) checkTables(from place, file *ast.File) {
	store := importName(file, storePackage)

	for node := range ast.Preorder(file) {
		w.checkTable(from, node, store)
	}
}

func (w *walker) checkTable(from place, node ast.Node, store string) {
	if isSelector(node, store, "NewTable") {
		w.report(node, "layers", "store.NewTable is refused in "+from.layer+": infrastructure builds the tables")
	}
}

// importName is the name that the file gives to a package, "" when it does not import it.
func importName(file *ast.File, path string) string {
	i := slices.IndexFunc(file.Imports, func(spec *ast.ImportSpec) bool { return pathOf(spec) == path })
	if i < 0 {
		return ""
	}

	renamed := cmp.Or(file.Imports[i].Name, ast.NewIdent(path[strings.LastIndex(path, "/")+1:]))

	return renamed.Name
}

// isSelector tells whether the node is owner.name.
func isSelector(node ast.Node, owner, name string) bool {
	selector, ok := node.(*ast.SelectorExpr)

	return ok && types.ExprString(selector) == owner+"."+name
}
