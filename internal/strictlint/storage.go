package strictlint

import (
	"go/ast"
	"go/types"
	"slices"
)

// holding is what a value gives of the tables.
type holding int

const (
	// nothing is any other value.
	nothing holding = iota
	// application is the *orbel.App, which gives the database to who holds it.
	application
	// handle is the database, which the routes and the module give to what opens its tables.
	handle
	// opened is a table, or what runs SQL.
	opened
)

// libraries are the drivers and the libraries that reach a database, with the packages under them.
var libraries = []string{
	"database/sql/driver", "entgo.io/ent", "github.com/Masterminds/squirrel", "github.com/aarondl/sqlboiler",
	"github.com/doug-martin/goqu", "github.com/glebarez/sqlite", "github.com/go-gorp/gorp", "github.com/go-jet/jet",
	"github.com/go-pg/pg", "github.com/go-rel/rel", "github.com/go-sql-driver/mysql", "github.com/jackc/pgx",
	"github.com/jmoiron/sqlx", "github.com/lib/pq", "github.com/mattn/go-sqlite3", "github.com/ncruces/go-sqlite3",
	"github.com/stephenafamo/bob", "github.com/upper/db", "github.com/uptrace/bun", "github.com/volatiletech/sqlboiler",
	"go.mongodb.org/mongo-driver", "gorm.io", "modernc.org/sqlite", "xorm.io", "zombiezen.com/go/sqlite",
}

// storageTypes are the types of the standard library and of the core that give the tables, by package.
var storageTypes = map[string]map[string]holding{
	orbelPackage:    {"App": application},
	storePackage:    {"Storage": handle, "KeyedTable": opened, "Connection": opened, "Seeder": opened},
	databasePackage: {"DB": handle},
	sqlPackage:      {"DB": opened, "Conn": opened, "Tx": opened, "Stmt": opened, "Row": opened, "Rows": opened},
}

// holdingOf is what a value of the type gives of the tables.
func holdingOf(of types.Type) holding {
	named := namedOf(of)
	if named == nil || named.Pkg() == nil {
		return nothing
	}

	if isUnder(named.Pkg().Path(), libraries) {
		return opened
	}

	return storageTypes[named.Pkg().Path()][named.Name()]
}

// namedOf is the name of the type, or of what it points to; nil for a type without a name.
func namedOf(of types.Type) *types.TypeName {
	switch of := types.Unalias(of).(type) {
	case *types.Pointer:
		return namedOf(of.Elem())
	case *types.Named:
		return of.Obj()
	}

	return nil
}

// receiverOf is the type that declares the method that is selected, even through a type that embeds it; nil for any
// other selection.
func receiverOf(selection *types.Selection) types.Type {
	if selection == nil {
		return nil
	}

	if method, ok := selection.Obj().(*types.Func); ok {
		return method.Signature().Recv().Type()
	}

	return nil
}

// served are the names of net/http that a server uses: a client of another API has none of them.
var served = []string{"Handler", "HandlerFunc", "ResponseWriter", "ServeMux", "Server"}

// answersHTTP tells whether the file answers requests: it uses a server of net/http, or more of the core than the
// application, which gives the tables too.
func (t typedFile) answersHTTP() bool {
	for node := range ast.Preorder(t.syntax) {
		if name, ok := node.(*ast.Ident); ok && isServed(t.info.Uses[name]) {
			return true
		}
	}

	return false
}

// isServed tells whether the name is one that only what answers requests uses.
func isServed(used types.Object) bool {
	switch packageOf(used) {
	case orbelPackage:
		return used.Name() != "App"
	case httpPackage:
		return slices.Contains(served, used.Name())
	}

	return false
}

// packageOf is the package that declares the name out of any function and any type, empty for another name.
func packageOf(used types.Object) string {
	if used == nil || used.Pkg() == nil || used.Parent() != used.Pkg().Scope() {
		return ""
	}

	return used.Pkg().Path()
}
