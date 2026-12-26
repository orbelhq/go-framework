package strictlint_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/v2/internal/strictlint"
)

// shopOf is a copy of the project testdata/shop, module shop, which uses this core, with other files by path.
func shopOf(t *testing.T, files map[string]string) string {
	t.Helper()

	root, rootErr := filepath.Abs(moduleRoot)
	requires, requiresErr := fs.ReadFile(os.DirFS(root), "go.mod")
	sums, sumsErr := fs.ReadFile(os.DirFS(root), "go.sum")
	folder := t.TempDir()

	if err := errors.Join(rootErr, requiresErr, sumsErr, os.CopyFS(folder, os.DirFS("testdata/shop"))); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(folder, "go.sum"), string(sums))
	writeFile(t, filepath.Join(folder, "go.mod"), strings.Replace(string(requires), "module "+module, "module shop", 1)+
		fmt.Sprintf("\nrequire %s v2.0.0\n\nreplace %s => %q\n", module, module, root))

	for name, content := range files {
		writeFile(t, filepath.Join(folder, filepath.FromSlash(name)), content)
	}

	return folder
}

// tablesOf are the findings of the project, a line each, from its folder.
func tablesOf(t *testing.T, folder string) []string {
	t.Helper()

	found, err := strictlint.CheckTables(t.Context(), folder)
	real, realErr := filepath.EvalSymlinks(folder)

	if err := errors.Join(err, realErr); err != nil {
		t.Fatal(err)
	}

	lines := make([]string, 0, len(found))
	local := strings.NewReplacer(real+string(filepath.Separator), "", folder+string(filepath.Separator), "")

	for _, finding := range found {
		lines = append(lines, local.Replace(finding.String()))
	}

	return lines
}

func TestOnlyTheServiceReachesTheTables(t *testing.T) {
	folder := shopOf(t, nil)
	found := tablesOf(t, folder)

	for place, message := range wantedIn(t, folder) {
		at := slices.IndexFunc(found, func(line string) bool {
			return strings.HasPrefix(line, place+":") && strings.Contains(line, message)
		})
		if at < 0 {
			t.Errorf("%s has no finding %q", place, message)

			continue
		}

		found = slices.Delete(found, at, at+1)
	}

	if len(found) > 0 {
		t.Errorf("findings that no line wants:\n%s", strings.Join(found, "\n"))
	}
}

// wantedLine is a line that breaks the rule, with what its finding says.
var wantedLine = regexp.MustCompile(`(?m)^.*// want: (.+)$`)

// wantedIn are the findings that the lines of the project want, by file:line.
func wantedIn(t *testing.T, folder string) map[string]string {
	t.Helper()

	lines := map[string]string{}
	err := fs.WalkDir(os.DirFS(folder), ".", func(path string, _ fs.DirEntry, err error) error {
		source, _ := fs.ReadFile(os.DirFS(folder), path) // A folder has no line.

		for _, at := range wantedLine.FindAllSubmatchIndex(source, -1) {
			place := fmt.Sprintf("%s:%d", filepath.FromSlash(path), bytes.Count(source[:at[0]], []byte("\n"))+1)
			lines[place] = string(source[at[2]:at[3]])
		}

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return lines
}

func TestAPackageThatDoesNotCompileIsAFinding(t *testing.T) {
	folder := shopOf(t, map[string]string{
		"internal/users/user.go":  "package users\n\ntype User struct{ ID Missing }\n",
		"internal/orders/part.go": "package orders\n\nfunc {\n",
	})
	found := strings.Join(tablesOf(t, folder), "\n")

	for _, text := range []string{
		"internal/users: this package does not compile, so its tables are not checked: ", "undefined: Missing",
		"internal/orders: this package does not compile", "expected 'IDENT'",
	} {
		if !strings.Contains(found, text) {
			t.Errorf("the findings have no %q:\n%s", text, found)
		}
	}
}

// rareLibrary is the folder of a library that no list knows, example.com/rare, which reaches a database. Its name has a
// space, as the path of a project may.
func rareLibrary(t *testing.T) string {
	t.Helper()

	folder := filepath.Join(t.TempDir(), "a library")
	writeFile(t, filepath.Join(folder, "go.mod"), "module example.com/rare\n\ngo 1.26.0\n")
	writeFile(t, filepath.Join(folder, "rare.go"),
		"package rare\n\nimport \"database/sql\"\n\nfunc Count(db any) bool { _, ok := db.(*sql.DB); return ok }\n")

	return folder
}

func TestALibraryThatReachesADatabaseHasNoPlaceBesideTheService(t *testing.T) {
	uses := "\n\nimport \"example.com/rare\"\n\nvar count = rare.Count\n"
	folder := shopOf(t, map[string]string{
		"internal/teams/handler.go": "package teams" + uses, "internal/teams/clients/one.go": "package clients" + uses,
		"bootstrap/sessions.go": strings.Replace(importing("bootstrap",
			"func count(app *orbel.App) bool { return rare.Count(app.DB()) }", module, "example.com/rare"),
			"\t\"github", "\torbel \"github", 1),
	})
	requires, err := fs.ReadFile(os.DirFS(folder), "go.mod")
	writeFile(t, filepath.Join(folder, "go.mod"), string(requires)+
		"\nrequire example.com/rare v0.0.0\n\nreplace example.com/rare => "+strconv.Quote(rareLibrary(t))+"\n")

	found := slices.DeleteFunc(tablesOf(t, folder), func(line string) bool { return !strings.Contains(line, "rare") })
	want := []string{"internal/teams/handler.go:3:8: example.com/rare is refused here: it reaches a database (roles)"}

	if err != nil || !slices.Equal(found, want) {
		t.Errorf("findings %q, %v, want %q", found, err, want)
	}
}

func TestAFolderThatGoCannotListIsAnError(t *testing.T) {
	_, err := strictlint.CheckTables(t.Context(), filepath.Join(t.TempDir(), "gone"))
	if err == nil || !strings.Contains(err.Error(), "list the packages of the project: ") {
		t.Errorf("CheckTables = %v, want the error of go list", err)
	}
}
