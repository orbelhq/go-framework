package orbel_test

import (
	"cmp"
	"go/build"
	"io/fs"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// declaredImport reads an import, one per line, that the graph declares: a package of the core, whose root has no
// name, or one of the two of the standard library or under them.
var declaredImport = regexp.MustCompile(
	`(?m)^(?:github\.com/orbelhq/go-framework/v3(?:/(.+))?|(net/http|database/sql)(?:/.+)?)$`)

// graph declares what each package of the core uses out of its tests: the other packages, then net/http and
// database/sql, with those under them, which tell the ones that know HTTP from the ones that know the database.
// ARCHITECTURE.md says what each one does.
var graph = map[string]string{
	".": "cache config database domain internal/mcp internal/noun internal/validation problem store " +
		"net/http database/sql",
	"cache":               "internal/atomicfile",
	"cmd/domains":         "internal/domains",
	"config":              "",
	"console":             ". database internal/domains internal/mcp internal/noun internal/strictlint net/http",
	"database":            "internal/noun database/sql",
	"domain":              "",
	"internal/atomicfile": "",
	"internal/domains":    "",
	"internal/mcp":        "internal/validation net/http",
	"internal/noun":       "",
	"internal/strictlint": "internal/noun",
	"internal/validation": "nullable net/http",
	"nullable":            "",
	"orbeltest":           ". config database internal/domains net/http",
	"problem":             "net/http",
	"store":               "database domain internal/noun database/sql",
}

func TestEachPackageUsesOnlyWhatTheGraphDeclares(t *testing.T) {
	folders := packageFolders(t)
	if declared := slices.Sorted(maps.Keys(graph)); !slices.Equal(folders, declared) {
		t.Fatalf("the packages are %v, and graph declares %v", folders, declared)
	}

	for _, folder := range folders {
		if used := usedBy(t, folder); !slices.Equal(used, slices.Sorted(strings.FieldsSeq(graph[folder]))) {
			t.Errorf("%s uses %v: declare it in graph, or keep the package apart from them", folder, used)
		}
	}
}

// packageFolders are the folders of the packages of the core, sorted, without testdata and the module servers/.
func packageFolders(t *testing.T) []string {
	t.Helper()

	folders := map[string]bool{}
	err := fs.WalkDir(os.DirFS("."), ".", func(file string, entry fs.DirEntry, err error) error {
		if entry.Name() == "testdata" || file == "servers" {
			return fs.SkipDir
		}

		if path.Ext(file) == ".go" {
			folders[path.Dir(file)] = true
		}

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return slices.Sorted(maps.Keys(folders))
}

// usedBy are the imports of the package that the graph declares, sorted.
func usedBy(t *testing.T, folder string) []string {
	t.Helper()

	imported, err := build.ImportDir(folder, 0)
	if err != nil {
		t.Fatal(err)
	}

	var used []string

	for _, match := range declaredImport.FindAllStringSubmatch(strings.Join(imported.Imports, "\n"), -1) {
		used = append(used, cmp.Or(match[1], match[2], "."))
	}

	slices.Sort(used)

	return slices.Compact(used)
}
