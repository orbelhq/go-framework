package console_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ofCore reads a file of the core, from the folder of this package.
func ofCore(t *testing.T, name string) string {
	t.Helper()

	content, err := fs.ReadFile(os.DirFS(".."), name)
	if err != nil {
		t.Fatal(err)
	}

	return string(content)
}

func TestCheckPassesOnPackagesOfTheStandardLibraryAndTheModuleCache(t *testing.T) {
	requires, sums := ofCore(t, "go.mod"), ofCore(t, "go.sum")
	inProject(t)
	_, required, _ := strings.Cut(requires, "\nrequire")
	file(t, "go.mod", "module app\n\ngo 1.26.12\n\nrequire"+required)
	file(t, "go.sum", sums)
	file(t, "store/store.go", "// Package store opens a database.\npackage store\n\nimport (\n\t\"database/sql\"\n\n"+
		"\t_ \"modernc.org/sqlite\"\n)\n\n// Open opens it.\n"+
		"func Open() (*sql.DB, error) { return sql.Open(\"sqlite\", \":memory:\") }\n")
	file(t, "store/store_test.go", "package store_test\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) { t.Log(1) }\n")
	expect(t, []string{"check"}, passing, 0, "✓ strict")
}

// outsideModule is the folder of a module outside the project, example.com/hid, whose package hid has One.
func outsideModule(t *testing.T) string {
	t.Helper()

	outside := t.TempDir()
	file(t, filepath.Join(outside, "go.mod"), "module example.com/hid\n\ngo 1.26.0\n")
	file(t, filepath.Join(outside, "hid.go"), "package hid\n\n// One is 1.\nconst One = 1\n")

	return outside
}

func TestCheckFailsOnAPackageThatTheBuildUsesAndNoStepChecks(t *testing.T) {
	inProject(t)
	file(t, "go.mod", "module app\n\ngo 1.26.0\n\nrequire example.com/hid v0.0.0\n\n"+
		"replace example.com/hid => "+outsideModule(t)+"\n")
	file(t, "testdata/kept/kept.go", "package kept\n\n// Two is 2.\nconst Two = 2\n")
	file(t, "main.go", "package main\n\nimport \"example.com/hid\"\n\nfunc main() { println(hid.One) }\n")
	file(t, "main_test.go", "package main\n\nimport (\n\t\"testing\"\n\n\t\"app/testdata/kept\"\n)\n\n"+
		"func TestTwo(t *testing.T) { t.Log(kept.Two) }\n")
	expect(t, []string{"check"}, passing, 1, "✗ strict\n", "\napp/testdata/kept: the build uses this package, which the "+
		"other steps do not check: move it into the packages of the project, or require a published module\n",
		"\nexample.com/hid: the build uses this package")
}

func TestCheckFailsOnAGoFileThatAllPackagesLeaveOut(t *testing.T) {
	inProject(t)

	mains := []string{".cmd/api/main.go", "_cmd/main.go", "vendor/x/x.go", "server/main.go", "testdata/api/main.go"}

	for _, path := range mains {
		file(t, path, "package main\n")
	}

	file(t, "server/go.mod", "module server\n")
	file(t, "testdata/fixture.go", "package fixture\n")
	left := ": ./... leaves this file out, unchecked: move it into a package of the project"
	expect(t, []string{"check"}, passing, 1, "✗ strict\n.cmd/api/main.go"+left+"\n_cmd/main.go"+left+
		"\nserver/main.go"+left+"\ntestdata/api/main.go"+left+"\nvendor/x/x.go"+left+"\n")
}

func TestCheckFailsWhenGoCannotListThePackages(t *testing.T) {
	t.Chdir(t.TempDir())
	expect(t, []string{"check"}, passing, 1, "✗ strict", "go list -deps -test", "./...: exit status 1\npattern ./...")
}
