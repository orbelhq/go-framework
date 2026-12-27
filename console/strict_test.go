package console_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/v3/internal/strictlint"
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

// inProjectRequiringTheCore runs the test in a project that requires the modules that the core requires.
func inProjectRequiringTheCore(t *testing.T) {
	t.Helper()

	requires, sums := ofCore(t, "go.mod"), ofCore(t, "go.sum")
	_, required, _ := strings.Cut(requires, "\nrequire")
	inProject(t)
	file(t, "go.mod", "module app\n\ngo 1.26.12\n\nrequire"+required)
	file(t, "go.sum", sums)
}

// mains writes a main package in each file.
func mains(t *testing.T, paths ...string) {
	t.Helper()

	for _, path := range paths {
		file(t, path, "package main\n\nfunc main() {}\n")
	}
}

func TestCheckPassesOnPackagesOfTheStandardLibraryAndTheModuleCache(t *testing.T) {
	inProjectRequiringTheCore(t)
	file(t, "internal/books/db.go", "// Package books opens one.\npackage books\n\nimport (\n\t\"database/sql\"\n\n"+
		"\t_ \"modernc.org/sqlite\"\n)\n\n// Open opens it.\n"+
		"func Open() (*sql.DB, error) { return sql.Open(\"sqlite\", \":memory:\") }\n")
	file(t, "tests/unit/one_test.go", "package unit\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) { t.Log(1) }\n")
	mains(t, "cmd/api/main.go", "internal/vendor/main.go")
	command("check").through(passing).passes(t, "✓ strict")
}

// outsideModule is the folder of a module outside the project, example.com/hid, whose package hid has One. Its name has
// a space, as the path of a project may.
func outsideModule(t *testing.T) string {
	t.Helper()

	outside := filepath.Join(t.TempDir(), "a module")
	file(t, filepath.Join(outside, "go.mod"), "module example.com/hid\n\ngo 1.26.0\n")
	file(t, filepath.Join(outside, "hid.go"), "package hid\n\n// One is 1.\nconst One = 1\n")

	return outside
}

func TestCheckFailsOnAPackageThatTheBuildUsesAndNoStepChecks(t *testing.T) {
	inProject(t)
	file(t, "go.mod", "module app\n\ngo 1.26.0\n\nrequire example.com/hid v0.0.0\n\n"+
		"replace example.com/hid => "+strconv.Quote(outsideModule(t))+"\n")
	file(t, "testdata/kept/kept.go", "package kept\n\n// Two is 2.\nconst Two = 2\n")
	file(t, "main.go", "package main\n\nimport \"example.com/hid\"\n\nfunc main() { println(hid.One) }\n")
	file(t, "main_test.go", "package main\n\nimport (\n\t\"testing\"\n\n\t\"app/testdata/kept\"\n)\n\n"+
		"func TestTwo(t *testing.T) { t.Log(kept.Two) }\n")
	command("check").rejects(t, "✗ strict\n", "\napp/testdata/kept: the build uses this package, which the "+
		"other steps do not check: move it into the packages of the project, or require a published module\n",
		"\nexample.com/hid: the build uses this package")
}

func TestCheckFailsOnAMainPackageThatAllPackagesLeaveOut(t *testing.T) {
	inProject(t)
	file(t, "go.mod", "module app\n\ngo 1.26.0\n\nignore ./cmd/extra\n")
	mains(t, ".cmd/api/main.go", "_cmd/main.go", "cmd/extra/main.go", "vendor/x/x.go", "server/main.go",
		"testdata/api/main.go")
	file(t, "server/go.mod", "module server\n")
	file(t, ".cache/fixture.go", "package fixture\n")
	left := ": ./... leaves this file out, unchecked: move it into a package of the project"
	command("check").rejects(t, "✗ strict\n.cmd/api/main.go"+left+"\n_cmd/main.go"+left+
		"\ncmd/extra/main.go"+left+"\nserver/main.go"+left+"\ntestdata/api/main.go"+left+"\nvendor/x/x.go"+left+"\n")
}

func TestCheckFailsOnAPackageOutOfTheFoldersOfAProject(t *testing.T) {
	inProject(t)
	mains(t, "main.go", "cmd/api/main.go")

	for _, folder := range []string{"bootstrap", "bootstrap/clients", "bootstrap/middleware", "config", "database/seeds"} {
		name := filepath.Base(folder)
		file(t, folder+"/"+name+".go", "// Package "+name+" is one.\npackage "+name+"\n")
	}

	moved := ": Go code lives in bootstrap/, bootstrap/middleware/, cmd/, database/, internal/ or tests/: " +
		"move this package\n"
	command("check").rejects(t, "✗ strict\n./"+moved+"./bootstrap/clients"+moved+"./config"+moved+"✓ tests")
}

func TestCheckSkipsAGoFileThatCannotBeRead(t *testing.T) {
	inProject(t)
	file(t, "testdata/kept.txt", "")

	if err := os.Symlink("gone", filepath.Join("testdata", "gone.go")); err != nil {
		t.Fatal(err)
	}

	command("check").through(passing).passes(t, "✓ strict")
}

func TestCheckFailsOnAFileOfTheDomainsThatIsNotUpToDate(t *testing.T) {
	inProject(t)
	file(t, "internal/tags/routes.go", "// Package tags is one.\npackage tags\n\n// Routes gives none.\n"+
		"func Routes() {}\n")

	stale := "✗ strict\nbootstrap/domains_gen.go: not up to date with the folders of internal/: run go generate ./...\n"
	command("check").rejects(t, stale)
	file(t, "internal/tags/v0.go", "package tags\n\nfunc RoutesV0() {}\n")
	command("check").rejects(t, "✗ strict\n", "tags.RoutesV0 has no version")
}

func TestCheckFailsOnAProjectItCannotWalk(t *testing.T) {
	project := t.TempDir()
	t.Chdir(project)

	if err := os.Remove(project); err != nil {
		t.Fatal(err)
	}

	command("check").rejects(t, "✗ strict\n", "no such file or directory")
}

func TestCheckFailsWhenGoCannotListThePackages(t *testing.T) {
	emptyFolder(t)
	command("check").rejects(t, "✗ strict", "go list -deps -test", "./...: exit status 1\npattern ./...")
}

func TestTheCodeThatMakeWritesKeepsTheStrictRules(t *testing.T) {
	inShop(t, one)
	command("make resource EnterpriseCustomerSite name:string mail:email link:url code:uuid day:date seen_at:datetime " +
		"stock:integer price:number live:boolean").passes(t)

	if findings, err := strictlint.CheckDir("."); err != nil || len(findings) > 0 {
		t.Errorf("CheckDir = %v, %v, want no finding", findings, err)
	}
}
