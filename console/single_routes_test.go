package console_test

import (
	"strings"
	"testing"
)

// singleAPI is routes/api.go as the skeleton writes it from 1.2: a list of domains for each version.
const singleAPI = "package routes\n\nimport (\n\t\"time\"\n\n\torbel \"github.com/orbelhq/go-framework\"\n\n" +
	"\t\"app/database/seeds\"\n\t\"app/internal/users\"\n)\n\n" +
	"// v1 is version 1 of the API.\nvar v1 = []func(r *orbel.Router, app *orbel.App){\n" +
	"\t// The users are open to anyone.\n\tusers.Routes,\n}\n\n" +
	"func API(cfg orbel.Config) *orbel.App {\n\tapp := orbel.New(cfg)\n\tapp.Version(1, v1...)\n" +
	"\tapp.AddSeeds(seeds.Users)\n\n\treturn app\n}\n"

// singleProject is a project whose only file of routes is singleAPI.
func singleProject(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	file(t, "go.mod", "module app\n\ngo 1.26.0\n")
	file(t, "routes/api.go", singleAPI)
}

func TestMakeResourceAddsALineToTheVersionOfTheAPI(t *testing.T) {
	singleProject(t)
	expectOutput(t, []string{"make", "resource", "Tag", "name:string"}, 0, "Created: internal/tags/tags.go, "+
		"internal/tags/interfaces/handler.go, internal/tags/interfaces/routes.go, internal/tags/interfaces/response.go, "+
		"internal/tags/application/service.go, internal/tags/application/params.go, internal/tags/domain/tag.go, "+
		"internal/tags/infrastructure/table.go, tests/feature/tags/tags_test.go\n"+
		"Added tags.Routes to version 1 in routes/api.go: the routes are served under /v1/tags.\n"+
		"With STORAGE_DRIVER=database, create the table: orbel make migration create_tags.\n")

	want := strings.NewReplacer("\t\"app/internal/users\"\n", "\t\"app/internal/tags\"\n\t\"app/internal/users\"\n",
		"\tusers.Routes,\n", "\tusers.Routes,\n\ttags.Routes,\n").Replace(singleAPI)
	if got := read(t, "routes/api.go"); got != want {
		t.Errorf("routes/api.go = %s", got)
	}
}

func TestMakeResourceImportsTheFirstDomainOfTheProject(t *testing.T) {
	singleProject(t)
	file(t, "routes/api.go", "package routes\n\nimport (\n\torbel \"github.com/orbelhq/go-framework\"\n)\n\n"+
		"var v1 = []func(r *orbel.Router, app *orbel.App){}\n")
	expect(t, []string{"make", "resource", "Tag", "name:string"}, nil, 0)
	hasText(t, map[string][]string{"routes/api.go": {
		"go-framework\"\n\n\t\"app/internal/tags\"\n)\n", "app *orbel.App){\n\ttags.Routes,\n}\n$",
	}})
}

func TestVersionNewListsTheDomainsOfTheLastVersion(t *testing.T) {
	singleProject(t)
	expectOutput(t, []string{"version", "new"}, 0, "Updated: routes/api.go\n"+
		"In the list v2, replace only the routes of the domains that break clients; v1 keeps working.\n")
	hasText(t, map[string][]string{"routes/api.go": {
		"\tapp.Version(1, v1...)\n\tapp.Version(2, v2...)\n",
		"\n// v2 is version 2 of the API, served under /v2: the routes of each domain, one line each.\n" +
			"var v2 = []func(r *orbel.Router, app *orbel.App){\n" +
			"\t// The users are open to anyone.\n\tusers.Routes,\n}\n\nfunc API(",
	}})
	expect(t, []string{"version", "new"}, nil, 0)
	hasText(t, map[string][]string{"routes/api.go": {"\tapp.Version(2, v2...)\n\tapp.Version(3, v3...)\n"}})
}

func TestVersionNewNeedsTheListOfTheLastVersion(t *testing.T) {
	singleProject(t)

	for calls, want := range map[string]string{
		"app.Version(1, V1)":          "routes/api.go has no list v1",
		"app.Version(latest, v1...)":  "routes/api.go has no list v1",
		"app.Deprecate(1, now, then)": "routes/api.go has no list v1",
	} {
		file(t, "routes/api.go", "package routes\n\nfunc API() {\n\t"+calls+"\n}\n")
		expect(t, []string{"version", "new"}, nil, 1, want)
	}
}

func TestMakeResourceRefusesAVersionWithoutItsList(t *testing.T) {
	singleProject(t)
	file(t, "routes/api.go", "package routes\n\nfunc API() {\n\tapp.Version(1, V1)\n}\n")
	expect(t, []string{"make", "resource", "Tag", "name:string"}, nil, 1,
		"routes/api.go declares version 1 without the list v1")
}
