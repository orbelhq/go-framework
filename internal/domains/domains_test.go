package domains_test

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/internal/domains"
	"github.com/orbelhq/go-framework/v3/orbeltest"
	_ "modernc.org/sqlite"
)

// contractCase is a case of domains.json, that every core proves.
type contractCase struct {
	Name    string
	Opened  int
	Domains map[string][]string
	Served  map[string][]string
	Pending []string
	Refused bool
}

// contract are the cases of the folder contract/ of orbelhq/.github.
func contract(t *testing.T) []contractCase {
	t.Helper()

	content, err := os.ReadFile("testdata/domains.json")
	if err != nil {
		t.Fatal(err)
	}

	var file struct{ Cases []contractCase }
	if err := json.Unmarshal(content, &file); err != nil {
		t.Fatal(err)
	}

	return file.Cases
}

// source is a project with its Go files, each with the declarations given.
func source(files map[string]string) fstest.MapFS {
	project := fstest.MapFS{"go.mod": {Data: []byte("module \"shop\" // the API\n")}, "internal": {Mode: os.ModeDir}}

	for name, code := range files {
		project[name] = &fstest.MapFile{Data: []byte(code)}
	}

	return project
}

// files are the Go files of the domains of a case, one for each role.
func (c contractCase) files() map[string]string {
	files := map[string]string{}

	for domain, roles := range c.Domains {
		for i, role := range roles {
			name, function := codeOf(role, i)
			files["internal/"+domain+"/"+name] = "package " + domain + "\n" + function
		}
	}

	return files
}

// codeOf is the file of a role and what it declares: routes:2 is the function RoutesV2 of a file of its own.
func codeOf(role string, i int) (name, function string) {
	kind, version, isEntry := strings.Cut(role, ":")
	if isEntry {
		return fmt.Sprintf("%s%d.go", kind, i), functionOf(kind, version)
	}

	return strings.Replace(role, "controller", "handler", 1) + ".go", ""
}

// functionOf is the function of an entry, routes and 2 for RoutesV2.
func functionOf(kind, version string) string {
	name := strings.ToUpper(kind[:1]) + kind[1:]

	if version != "1" {
		name += "V" + strings.TrimPrefix(version, "V")
	}

	return "\nfunc " + name + "() {}\n"
}

// serve is what the API declares for the domains found: each entry answers at a path of its own.
func (c contractCase) serve(found []domains.Domain) func(app *orbel.App) {
	served := orbel.Domains{}

	for _, domain := range found {
		served[domain.Folder] = map[int]func(app *orbel.App) orbel.Routes{}

		for version, name := range domain.Entries {
			served[domain.Folder][version] = routesAt("/" + domain.Folder + "/" + strings.ToLower(name))
		}
	}

	return func(app *orbel.App) { app.Versions(c.Opened); app.Domains(served) }
}

// routesAt is an entry that answers at the path.
func routesAt(path string) func(app *orbel.App) orbel.Routes {
	routes := orbel.Routes{orbel.Get(path, answer)}

	return func(*orbel.App) orbel.Routes { return routes }
}

func answer(*orbel.Request, orbel.None) (any, error) { return nil, nil }

// paths are the paths that the case expects: /v2/users/routes for users routes:1 in version 2.
func (c contractCase) paths() []string {
	var paths []string

	for version := range c.Opened {
		for _, entry := range c.Served[strconv.Itoa(version+1)] {
			path := strings.NewReplacer(" ", "/", ":1", "", ":", "v").Replace(entry)
			paths = append(paths, fmt.Sprintf("/v%d/%s", version+1, path))
		}
	}

	return paths
}

func TestEachVersionIsServedByTheEntryOfTheContract(t *testing.T) {
	for _, contracted := range contract(t) {
		t.Run(contracted.Name, contracted.prove)
	}
}

// prove runs the case.
func (c contractCase) prove(t *testing.T) {
	found, err := domains.Find(source(c.files()))
	if (err != nil) != c.Refused {
		t.Fatalf("find() fails with %v, refused is %t", err, c.Refused)
	}

	if err == nil {
		c.expect(t, orbeltest.New(t, c.serve(found)).App())
	}
}

// expect fails the test unless the API serves and leaves out what the case says.
func (c contractCase) expect(t *testing.T, app *orbel.App) {
	t.Helper()

	var paths []string
	for route := range app.Endpoints() {
		paths = append(paths, route.Path)
	}

	if want := c.paths(); !slices.Equal(paths, want) {
		t.Errorf("the API serves %q, want %q", paths, want)
	}

	if pending := app.Pending(); len(pending) != len(c.Pending) {
		t.Errorf("Pending() = %q, want %q", pending, c.Pending)
	}
}

// shop are files of a project, whose domains are order-lines and users.
var shop = map[string]string{
	"internal/users/routes.go":                "package users\n\nfunc Routes() {}\n\nfunc RoutesV10() {}\n",
	"internal/users/module.go":                "package users\n\nfunc ModuleV2() {}\n\nfunc RoutesV2() {}\n",
	"internal/users/routes_test.go":           "package users_test\n\nfunc RoutesV3() {}\n",
	"internal/users/more.go":                  "package users\n\nfunc (User) Routes() {}\n\nvar RoutesV4 = 1\n",
	"internal/order-lines/routes.go":          "package orderlines\n\nfunc Routes() {}\n",
	"internal/notes/testdata/interfaces/a.go": "package interfaces\n",
	"internal/_draft/routes.go":               "package draft\n\nfunc Routes() {}\n",
	"internal/payments/handler.go":            "package payments\n\nfunc Webhooks() {}\n",
	"internal/testdata/tags/file.txt":         "",
	"internal/notes.txt":                      "",
}

// ofShop is the end of the file of shop, with a domain that a command adds.
const ofShop = `
import (
	orbel "github.com/orbelhq/go-framework/v3"

	orderlines "shop/internal/order-lines"
	"shop/internal/tags"
	"shop/internal/users"
)

// API declares the API: what app.go adds to it, then the domains of internal/, each entry with its first version.
func API(app *orbel.App) {
	configure(app)
	app.Domains(orbel.Domains{
		"order-lines": {1: orderlines.Routes},
		"tags":        {1: tags.Routes},
		"users":       {1: users.Routes, 2: users.ModuleV2, 10: users.RoutesV10},
	})
}
`

func TestTheFileGivesEachEntryWithItsVersion(t *testing.T) {
	added := domains.Domain{Folder: "tags", Package: "tags", Entries: map[int]string{1: "Routes"}}

	code, err := domains.Code(source(shop), added)
	if got := string(code); err != nil || got != domains.Header+ofShop {
		t.Errorf("Code() = %s and %v, want %s", got, err, domains.Header+ofShop)
	}
}

func TestTwoPackagesOfOneNameHaveAnImportEach(t *testing.T) {
	code, err := domains.Code(source(map[string]string{
		"internal/old/tags.go":  "package tags\n\nfunc Routes() {}\n",
		"internal/tags/tags.go": "package tags\n\nfunc Routes() {}\n",
		"internal/orbel/a.go":   "package orbel\n\nfunc Routes() {}\n",
	}))
	for _, want := range []string{
		"\ttags \"shop/internal/old\"\n\torbel2 \"shop/internal/orbel\"\n\ttags2 \"shop/internal/tags\"\n",
		`"old":   {1: tags.Routes},`, `"orbel": {1: orbel2.Routes},`, `"tags":  {1: tags2.Routes},`,
	} {
		if err != nil || !strings.Contains(string(code), want) {
			t.Errorf("Code() = %s and %v, want %s", code, err, want)
		}
	}
}

func TestAProjectIsStaleWhenItsFileHoldsOtherDomains(t *testing.T) {
	routes := map[string]string{"internal/users/routes.go": "package users\n\nfunc Routes() {}\n"}
	served := source(routes)
	code, codeErr := domains.Code(served)
	served[domains.File] = &fstest.MapFile{Data: code}
	changed := source(map[string]string{"internal/tags/routes.go": "package tags\n\nfunc Routes() {}\n"})
	changed[domains.File] = served[domains.File]

	for name, c := range map[string]struct {
		project fstest.MapFS
		isStale bool
	}{
		"up to date": {served, false}, "another domain": {changed, true}, "no file": {source(routes), true},
		"nothing to serve": {source(nil), false}, "no folder": {fstest.MapFS{}, false},
	} {
		if isStale, err := domains.IsStale(c.project); codeErr != nil || err != nil || isStale != c.isStale {
			t.Errorf("%s: IsStale() = %t and %v, want %t", name, isStale, err, c.isStale)
		}
	}
}

// wrongFiles are files that a project cannot have, by a part of the reason.
var wrongFiles = map[string]map[string]string{
	"routes.go:1:9": {"internal/users/routes.go": "package\n"},
	"internal/users/interfaces answers nobody: write func Routes in internal/users/routes.go": {
		"internal/users/interfaces/routes.go": "package interfaces\n",
	},
	"users.RoutesV1 has no version: write RoutesV2, or Routes for the first one": {
		"internal/users/routes.go": "package users\n\nfunc RoutesV1() {}\n",
	},
	"internal/users declares Module twice": {
		"internal/users/a.go": "package users\n\nfunc Module() {}\n",
		"internal/users/b.go": "package users\n\nfunc Module() {}\n",
	},
}

func TestAWrongEntryIsNamed(t *testing.T) {
	for want, files := range wrongFiles {
		refuses(t, source(files), want)
	}
}

func TestAProjectThatCannotBeReadIsNamed(t *testing.T) {
	unnamed, missing, closed := source(shop), source(shop), source(shop)
	unnamed["go.mod"] = &fstest.MapFile{Data: []byte("go 1.26.0\n")}
	delete(missing, "go.mod")
	closed["internal/users/routes.go"].Mode = os.ModeDir

	refuses(t, unnamed, "go.mod names no module")
	refuses(t, missing, "open go.mod")
	refuses(t, closed, "internal/users/routes.go")
}

// refuses fails the test unless the project is refused with the reason.
func refuses(t *testing.T, project fstest.MapFS, reason string) {
	t.Helper()

	_, codeErr := domains.Code(project)
	_, staleErr := domains.IsStale(project)

	for _, err := range []error{codeErr, staleErr} {
		if err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("the project is refused with %v, want %q", err, reason)
		}
	}
}
