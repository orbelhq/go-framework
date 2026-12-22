package console_test

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestMakeResourceAddsItsRoutesToTheFunctionWhateverItsLayout(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/v1.go", "package routes\n\n// V1 is version 1.\nfunc V1(r *orbel.Router, _ *orbel.App) {\n"+
		"\tr.Get(\"/ping\", func(*orbel.Request) (any, error) {\n\t\treturn nil, nil\n\t})\n} // end of V1\n\n"+
		"func helper() {\n}\n")
	expect(t, []string{"make", "resource", "Tag", "name:string"}, nil, 0)
	hasText(t, map[string][]string{
		"routes/v1.go": {"\t})\n\ttagRoutes(r, app)\n} // end of V1\n\nfunc helper() {\n}\n$"},
		"routes/tags.go": {"^package routes\n\nimport (\n\torbel \"github.com/orbelhq/go-framework\"\n\n" +
			"\t\"app/internal/tags\"\n)\n\n// tagRoutes declares the routes of the tags.\n"},
	})
}

func TestVersionNewRenamesTheFunctionNotItsText(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/api.go", "package routes\n\nfunc API() *orbel.App {\n\tapp := orbel.New(cfg)\n"+
		"\tapp.Version(1, V1)\n\t// app.Version(9, V9) once it is ready\n\tprintln(1)\n\tcfg.app.Version(8, V8)\n"+
		"\tapp.Run()\n\t<-done\n\n\treturn app\n}\n")
	file(t, "routes/v1.go", "package routes\n\n// V1 is version 1 of the API, under /v1; v10 is far.\n"+
		"func V1(r *orbel.Router, app *orbel.App) {\n\t// V1 keeps the old names.\n\tr.Get(\"/v1\", nil)\n}\n\n"+
		"var first = V1\n")
	expect(t, []string{"version", "new"}, nil, 0)
	hasText(t, map[string][]string{
		"routes/v2.go": {"^package routes\n\n// V2 is version 2 of the API, under /v2; v10 is far.\n" +
			"func V2(r *orbel.Router, " +
			"app *orbel.App) {\n\t// V1 keeps the old names.\n\tr.Get(\"/v1\", nil)\n}\n\nvar first = V2\n$"},
		"routes/api.go": {"\tapp.Version(1, V1)\n\tapp.Version(2, V2)\n" +
			"\t// app.Version(9, V9) once it is ready\n\tprintln(1)\n\tcfg.app.Version(8, V8)\n"},
	})
}

func TestVersionDeprecateLeavesACommentedCallAlone(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/api.go", "package routes\n\nimport orbel \"github.com/orbelhq/go-framework\"\n\n"+
		"func API() *orbel.App {\n\tapp := orbel.New(cfg)\n\t// app.Deprecate(1, x, y) was undone\n"+
		"\tapp.Version(1, V1)\n\tapp.Deprecate(1, time.Time{}, time.Time{})\n\n\treturn app\n}\n")
	expect(t, []string{"version", "deprecate", "1"}, nil, 0)

	got := read(t, "routes/api.go")
	if slices.Contains([]bool{
		strings.Count(got, "\tapp.Deprecate(1, time.Date(") == 1, !strings.Contains(got, "time.Time{}, time.Time{}"),
		strings.Contains(got, "// app.Deprecate(1, x, y) was undone"),
		strings.HasPrefix(got, "package routes\n\nimport \"time\"\n\nimport orbel"),
	}, false) {
		t.Errorf("routes/api.go = %s", got)
	}
}

func TestMakeResourceKeepsTheFileOfRoutesOfAnotherDomain(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/tags.go", "package routes\n")
	expect(t, []string{"make", "resource", "Tag", "name:string"}, nil, 1)
	hasText(t, map[string][]string{"routes/tags.go": {"^package routes\n$"}})

	if _, err := os.Stat("internal/tags"); err == nil {
		t.Error("make resource wrote internal/tags next to the routes of another domain")
	}
}

func TestMakeResourceFillsAnEmptyFunction(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/v1.go", "package routes\n\nfunc V1(r *orbel.Router, app *orbel.App) {}\n")
	expect(t, []string{"make", "resource", "Tag", "name:string"}, nil, 0)
	hasText(t, map[string][]string{"routes/v1.go": {"app *orbel.App) {\n\ttagRoutes(r, app)\n}\n$"}})
}
