package console_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// listedV1 is version 1 as the skeleton writes it: V1 runs the routes of each domain of the list v1Routes.
const listedV1 = "package routes\n\nimport orbel \"github.com/orbelhq/go-framework\"\n\n" +
	"// V1 is version 1 of the API: every route is served under /v1.\n" +
	"func V1(r *orbel.Router, app *orbel.App) {\n\tfor _, domainRoutes := range v1Routes {\n" +
	"\t\tdomainRoutes(r, app)\n\t}\n}\n\n// v1Routes are the routes of each domain of version 1.\n" +
	"var v1Routes = []func(r *orbel.Router, app *orbel.App){\n\tuserRoutes,\n}\n"

// listProject is a project whose version 1 is listedV1.
func listProject(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/v1.go", listedV1)
}

func TestMakeResourceAddsItsRoutesToTheListOfTheVersion(t *testing.T) {
	listProject(t)
	expect(t, []string{"make", "resource", "Tag", "name:string"}, nil, 0)
	hasText(t, map[string][]string{"routes/v1.go": {
		"^" + strings.Replace(listedV1, "\tuserRoutes,\n", "\tuserRoutes,\n\ttagRoutes,\n", 1) + "$",
	}})
}

func TestVersionNewRenamesTheListOfTheDomains(t *testing.T) {
	listProject(t)
	expect(t, []string{"version", "new"}, nil, 0)
	expect(t, []string{"make", "resource", "Tag", "name:string"}, nil, 0)
	hasText(t, map[string][]string{
		"routes/v2.go": {"^" + strings.NewReplacer("V1", "V2", "version 1", "version 2", "/v1", "/v2",
			"v1Routes", "v2Routes").Replace(listedV1) + "$"},
		"routes/v1.go": {"\tuserRoutes,\n\ttagRoutes,\n}\n$"},
	})
}

func TestFiftyDomainsKeepTheVersionsShort(t *testing.T) {
	listProject(t)

	for i := range 50 {
		expect(t, []string{"make", "resource", fmt.Sprintf("Model%c%c", 'A'+i/26, 'a'+i%26), "name:string"}, nil, 0)
	}

	expect(t, []string{"version", "new"}, nil, 0)

	listsDomains(t, "routes/v1.go", 51)
	listsDomains(t, "routes/v2.go", 51)
}

// listsDomains checks that the version lists that many domains, one line each, in a file that stays short.
func listsDomains(t *testing.T, version string, count int) {
	t.Helper()

	if code := read(t, version); strings.Count(code, "Routes,\n") != count || strings.Count(code, "\n") > count+20 {
		t.Errorf("%s:\n%s", version, code)
	}
}

// loopedV1 is a V1 that runs the list v1Routes, before the declaration of the list.
const loopedV1 = "package routes\n\nimport orbel \"github.com/orbelhq/go-framework\"\n\n" +
	"func V1(r *orbel.Router, app *orbel.App) {\n\tfor _, domainRoutes := range v1Routes {\n" +
	"\t\tdomainRoutes(r, app)\n\t}\n}\n\n"

// routesType is the type of the list of the routes of the domains.
const routesType = "[]func(r *orbel.Router, app *orbel.App)"

// called is the end of a V1 to which make resource added the call of the routes of the tags.
const called = "\t}\n\ttagRoutes(r, app)\n}\n"

// local is a list of a function, which is not the list of the version.
const local = "var v1Routes " + routesType + "\n\nfunc local() {\n\tvar v1Routes = " + routesType +
	"{}\n\t_ = v1Routes\n}\n"

// listings are declarations of the list, or of a variable that is not the list, and the end of routes/v1.go after
// make resource Tag.
var listings = map[string]string{
	"var v1Routes = " + routesType + "{userRoutes}\n":                "userRoutes,\n\ttagRoutes,\n}\n$",
	"var v1Routes = " + routesType + "{\n\tuserRoutes, fooRoutes}\n": "\tuserRoutes, fooRoutes,\n\ttagRoutes,\n}\n$",
	"var (\n\tv1Routes = " + routesType + "{\n\t\tuserRoutes,\n\t}\n\tother = 1\n)\n": "\t\tuserRoutes,\n" +
		"\t\ttagRoutes,\n\t}\n\tother = 1\n)\n$",
	"var v1Routes " + routesType + "\n":                         called,
	"var other, v1Routes = 1, " + routesType + "{userRoutes}\n": called,
	"var v1Others = " + routesType + "{userRoutes}\n":           called,
	local: called + "\nvar v1Routes " + routesType + "\n\nfunc local() {\n\tvar v1Routes = " + routesType + "{}\n",
	"var v1Routes = routesOf()\n\nfunc routesOf() " + routesType + " {\n" + "\treturn nil\n}\n": called,
}

func TestMakeResourceFindsTheListWhereverItIsDeclared(t *testing.T) {
	for declaration, end := range listings {
		addsTag(t, loopedV1+declaration, end)
	}
}

// addsTag runs make resource Tag in a project whose routes/v1.go is the code, and checks the end of the file.
func addsTag(t *testing.T, code, end string) {
	t.Helper()
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/v1.go", code)
	expect(t, []string{"make", "resource", "Tag", "name:string"}, nil, 0)
	hasText(t, map[string][]string{"routes/v1.go": {end}})
}

func TestVersionNewRenamesAListOfABlock(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/v1.go", loopedV1+"var (\n\t// v1Routes are of version 1.\n\tv1Routes = "+routesType+"{}\n)\n")
	expect(t, []string{"version", "new"}, nil, 0)
	hasText(t, map[string][]string{"routes/v2.go": {"\t// v2Routes are of version 2.\n\tv2Routes = "}})
}

func TestAModelCannotTakeTheNameOfAVersion(t *testing.T) {
	listProject(t)
	expect(t, []string{"make", "resource", "V2", "name:string"}, nil, 2, "V2 is the name of a version of the API")
}

func TestMakeResourceWritesNoRoutesForAVersionItCannotChange(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/v1.go", "package routes\n")
	expect(t, []string{"make", "resource", "Tag", "name:string"}, nil, 1, "routes/v1.go has no func V1")

	if _, err := os.Stat("routes/tags.go"); err == nil {
		t.Error("make resource wrote routes/tags.go for a version it could not change")
	}
}
