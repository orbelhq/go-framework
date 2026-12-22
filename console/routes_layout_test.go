package console_test

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

// listedV1 is version 1 as the skeleton writes it from 1.1: V1 runs the routes of each domain of the list v1Routes.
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
	"var v1Routes = " + routesType + "{userRoutes,}\n":                      "{userRoutes,\n\ttagRoutes,\n}\n$",
	"var v1Routes = " + routesType + "{userRoutes /* a, b */}\n":            "{userRoutes, /* a, b */\n\ttagRoutes,\n}\n$",
	"var v1Routes = " + routesType + "{userRoutes /* c */,}\n":              "{userRoutes, /* c */\n\ttagRoutes,\n}\n$",
	"var v1Routes = map[string]func(){}\n":                                  called,
	"var v1Routes = [1]func(r *orbel.Router, app *orbel.App){userRoutes}\n": called,
	"var hook = func() {\n\tvar v1Routes = " + routesType + "{}\n\t_ = v1Routes\n}\n\nvar v1Routes = " + routesType +
		"{userRoutes}\n": "\t_ = v1Routes\n}\n\nvar v1Routes = " + routesType + "{userRoutes,\n\ttagRoutes,\n}\n$",
	"var v1Routes, other = " + routesType + "{userRoutes}, 1\n": called,
	"var v1Routes " + routesType + "\n":                         called,
	"var other, v1Routes = 1, " + routesType + "{userRoutes}\n": called,
	"var v1Others = " + routesType + "{userRoutes}\n":           called,
	local: called + "\nvar v1Routes " + routesType + "\n\nfunc local() {\n\tvar v1Routes = " + routesType + "{}\n",
	"var v1Routes = routesOf()\n\nfunc routesOf() " + routesType + " {\n" + "\treturn nil\n}\n": called,
}

func TestMakeResourceFindsTheListWhereverItIsDeclared(t *testing.T) {
	for _, declaration := range slices.Sorted(maps.Keys(listings)) {
		t.Run(declaration, addsTagAfter(declaration))
	}
}

// addsTagAfter is the test of make resource Tag after the declaration of listings.
func addsTagAfter(declaration string) func(t *testing.T) {
	return func(t *testing.T) { addsTag(t, loopedV1+declaration, listings[declaration]) }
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
	file(t, "routes/v1.go", loopedV1+"// The lists of version 1.\nvar (\n\t// v1Routes are of version 1.\n\tv1Routes = "+
		routesType+"{}\n)\n")
	expect(t, []string{"version", "new"}, nil, 0)
	hasText(t, map[string][]string{"routes/v2.go": {"\t// v2Routes are of version 2.\n\tv2Routes = "}})
}

func TestVersionNewKeepsTheWordsThatNameNoVersion(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	const words = "XV1, since v1.4, version 1.4, V1.2, V10, /v10, subversion 1,\n// dev1Routes"
	file(t, "routes/v1.go", "package routes\n\n// V1 is version 1, v1, of "+words+", under /v1: v1Routes.\n"+
		"func V1(r *orbel.Router, app *orbel.App) {\n}\n")
	expect(t, []string{"version", "new"}, nil, 0)
	hasText(t, map[string][]string{"routes/v2.go": {"// V2 is version 2, v2, of " + words + ", under /v2: v2Routes.\n"}})
}

func TestVersionNewWritesNothingWithoutTheVersionsOfTheProject(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/api.go", "package routes\n")
	expect(t, []string{"version", "new"}, nil, 1, "routes/api.go has no app.Version(...) line")

	if _, err := os.Stat("routes/v2.go"); err == nil {
		t.Error("version new wrote routes/v2.go without registering it")
	}
}

func TestMakeAPIWritesNothingWhenAVersionCannotTakeItsDomain(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "openapi.json", document)
	file(t, "routes/v2.go", "package routes\n")
	expect(t, []string{"make", "api"}, nil, 1, "routes/v2.go has no func V2")

	if _, err := os.Stat("internal/products"); err == nil {
		t.Error("make api wrote internal/products before it refused routes/v2.go")
	}
}

func TestVersionNewRegistersTheVersionBeforeItsFile(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	folder(t, "routes/v2.go", 0o750)
	expect(t, []string{"version", "new"}, nil, 1, "is a directory")
	hasText(t, map[string][]string{"routes/api.go": {"app.Version(2, V2)"}})
}

func TestMakeAPIRegistersTheVersionBeforeItsFile(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "openapi.json", document)

	link(t, "missing/v2.go", "routes/v2.go")
	expect(t, []string{"make", "api"}, nil, 1, "openat routes/v2.go: no such file")
	hasText(t, map[string][]string{"routes/api.go": {"app.Version(2, V2)"}})

	if _, err := os.Stat("routes/orders.go"); err == nil {
		t.Error("make api wrote routes/orders.go before its version")
	}
}

func TestMakeResourceRefusesALinkInPlaceOfItsRoutes(t *testing.T) {
	listProject(t)

	link(t, "missing.go", "routes/tags.go")
	expect(t, []string{"make", "resource", "Tag", "name:string"}, nil, 1, "routes/tags.go already exists")

	if _, err := os.Stat("internal/tags"); err == nil {
		t.Error("make resource wrote internal/tags before it refused routes/tags.go")
	}
}

func TestMakeAPIWritesNothingWhenTheRoutesOfADomainExist(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "openapi.json", document)
	file(t, "routes/orders.go", "package routes\n")
	expect(t, []string{"make", "api"}, nil, 1, "routes/orders.go already exists")

	if _, err := os.Stat("internal/products"); err == nil {
		t.Error("make api wrote internal/products before it refused routes/orders.go")
	}
}

func TestVersionNewRenamesAListDeclaredSecond(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/v1.go", loopedV1+"var other, v1Routes = 1, "+routesType+"{}\n")
	expect(t, []string{"version", "new"}, nil, 0)
	hasText(t, map[string][]string{"routes/v2.go": {"\nvar other, v2Routes = 1, "}})
}

func TestVersionNewRenamesAListThatIsNoLiteral(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/v1.go", loopedV1+"var v1Routes = routesOf()\n")
	expect(t, []string{"version", "new"}, nil, 0)
	hasText(t, map[string][]string{"routes/v2.go": {"range v2Routes {", "\nvar v2Routes = routesOf()\n$"}})
}

func TestAModelCannotTakeTheNameOfAVersion(t *testing.T) {
	listProject(t)
	expect(t, []string{"make", "resource", "V2", "name:string"}, nil, 2, "V2 is the name of a version of the API")
	expect(t, []string{"make", "resource", "V10", "name:string"}, nil, 2, "V10 is the name of a version of the API")
	expect(t, []string{"make", "resource", "V2Route", "name:string"}, nil, 0)
	expect(t, []string{"make", "resource", "TV2", "name:string"}, nil, 0)
}

func TestMakeResourceWritesNoRoutesForAVersionItCannotChange(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/v1.go", "package routes\n")
	expect(t, []string{"make", "resource", "Tag", "name:string"}, nil, 1, "routes/v1.go has no func V1")

	if _, err := os.Stat("routes/tags.go"); err == nil {
		t.Error("make resource wrote routes/tags.go for a version it could not change")
	}

	if _, err := os.Stat("internal/tags"); err == nil {
		t.Error("make resource wrote internal/tags for a version it could not change")
	}
}

func TestMakeResourceWritesNothingWhenTheTestOfItsDomainExists(t *testing.T) {
	listProject(t)
	file(t, "tests/feature/tags/tags_test.go", "package tags_test\n")
	expect(t, []string{"make", "resource", "Tag", "name:string"}, nil, 1, "tests/feature/tags/tags_test.go already exists")

	if _, err := os.Stat("internal/tags"); err == nil {
		t.Error("make resource wrote internal/tags before it refused its test")
	}
}
