package strictlint_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/internal/strictlint"
)

// everyStorage reaches the storage in each way: three imports, then a table under the name of its package.
const everyStorage = `package p

import (
	_ "database/sql"
	_ "github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/store"
)

var table = store.NewTable[int](nil)

var other = p.NewTable(store.SortBy(""))
`

// renamedStore builds a table under another name of the package store.
const renamedStore = `package p

import tables "github.com/orbelhq/go-framework/store"

var table = tables.NewTable[int](nil)
`

func TestOnlyTheInfrastructureReachesTheStorage(t *testing.T) {
	for file, want := range map[string][]int{
		"internal/users/interfaces/a.go":       {4, 5, 9},
		"internal/users/application/a.go":      {4, 5, 9},
		"internal/users/domain/a.go":           {4, 5, 6, 9},
		"internal/users/domain/money/a.go":     {4, 5, 6, 9},
		"internal/users/infrastructure/a.go":   nil,
		"internal/users/application/a_test.go": nil,
		"internal/users/a.go":                  nil,
		"routes/a.go":                          nil,
	} {
		t.Run(file, func(t *testing.T) { refusesStorage(t, file, everyStorage, want) })
	}
}

func TestATableIsRefusedUnderAnyNameOfItsPackage(t *testing.T) {
	refusesStorage(t, "internal/users/application/a.go", renamedStore, []int{5})
}

// refusesStorage fails the test unless the file of that source has a finding of the rule layers on each of the lines.
func refusesStorage(t *testing.T, file, source string, want []int) {
	t.Helper()

	root := t.TempDir()
	writeFiles(t, root, source, filepath.FromSlash(file))
	findings, err := strictlint.CheckDir(root)

	if err != nil || !slices.EqualFunc(findings, want, onLine) {
		t.Errorf("findings in %s = %q, %v; want the lines %d", file, format(findings), err, want)
	}
}

// onLine tells whether a finding of the rule layers is on the line.
func onLine(finding strictlint.Finding, line int) bool {
	return finding.Rule == "layers" && finding.Position.Line == line
}
