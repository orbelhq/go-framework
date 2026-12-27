package console_test

import (
	"reflect"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
)

// usersV2 are the routes of a domain in version 2.
func usersV2(*orbel.App) orbel.Routes { return nil }

func TestRoutesListsTheRoutes(t *testing.T) {
	emptyFolder(t)
	command("routes").passes(t, "^METHOD  PATH       VERSION  HANDLER            SUMMARY\n"+
		"GET     /v1/users  1        console_test.show  List the users\n"+
		"POST    /hooks              console_test.show  \n$")
}

func TestRoutesGivesAnAgentWhatEachRouteTakes(t *testing.T) {
	emptyFolder(t)

	var printed struct {
		Routes []map[string]any `json:"routes"`
	}

	command("routes --json").run(t).decode(t, &printed)

	input := map[string]any{"type": "object", "properties": map[string]any{"name": map[string]any{"type": "string"}}}
	if want := []map[string]any{{
		"method": "GET", "path": "/v1/users", "version": 1.0, "handler": "console_test.show",
		"summary": "List the users", "tool": false, "input": input,
	}, {
		"method": "POST", "path": "/hooks", "version": nil, "handler": "console_test.show",
		"summary": "", "tool": true, "input": input,
	}}; !reflect.DeepEqual(printed.Routes, want) {
		t.Errorf("routes = %v, want %v", printed.Routes, want)
	}
}

func TestRoutesNamesTheEntriesWhoseVersionIsNotOpen(t *testing.T) {
	emptyFolder(t)

	unopened := func(app *orbel.App) { app.Domains(orbel.Domains{"users": {2: usersV2}}) }
	command("routes").on(unopened).passes(t, "\nNot served, as its version is not open: console_test.usersV2\n")
	command("routes --json").on(unopened).passes(t, `{"routes":[],"pending":["console_test.usersV2"]}`)
	command("routes --json").passes(t, `"pending":[]}`)
}

func TestListShowsTheCommands(t *testing.T) {
	emptyFolder(t)
	command("").passes(t, "Orbel ", "  make resource ", "  version deprecate ")
	command("list --json").passes(t, `{"version":"`, `"commands":[{"name":"about"`)
}

func TestAnUnknownCommandIsAUsageError(t *testing.T) {
	emptyFolder(t)
	command("nope").fails(t, 2, "^unknown command \"nope\": run orbel list\n$")
	command("make").fails(t, 2, "unknown command")
}

func TestOpenAPIPrintsOrWritesTheDocument(t *testing.T) {
	emptyFolder(t)
	command("openapi").passes(t, `"openapi": "3.1.0"`, `"/v1/users"`)
	command("openapi --output=openapi.json").passes(t, "^Written: openapi.json\n$")
	holds(t, "openapi.json", `"/v1/users"`)
	command("openapi --output=openapi.json --json").passes(t, `^{"written":"openapi.json"}`+"\n$")
	command("openapi --output=missing/openapi.json").fails(t, 1, "missing/openapi.json")
	command("openapi --output=../openapi.json").fails(t, 1, "../openapi.json")
}

func TestCachePruneDeletesWhatHasExpired(t *testing.T) {
	emptyFolder(t)
	command("cache prune --json").passes(t, `^{"pruned":true}`+"\n$")
	command("cache prune").passes(t, "^Expired entries deleted.\n$")
	file(t, "storage/broken", "")
	t.Setenv("CACHE_PATH", "storage/broken")
	command("cache prune").fails(t, 1, "not a directory")
}

func TestCacheClearEmptiesTheCache(t *testing.T) {
	emptyFolder(t)
	command("cache clear --json").passes(t, `^{"cleared":true}`+"\n$")
	command("cache clear").passes(t, "^Cache cleared.\n$")
	file(t, "storage/broken", "")
	t.Setenv("CACHE_PATH", "storage/broken")
	command("cache clear").fails(t, 1, "not a directory")
}

func TestAFlagStandsAnywhere(t *testing.T) {
	emptyFolder(t)
	command("--json make migration create_a").passes(t, `{"files":["database/migrations/0001_create_a.sql"],"next":""}`)
	command("make migration --json create_b").passes(t, `{"files":["database/migrations/0002_create_b.sql"],"next":""}`)
	command("make migration create_c --json").passes(t, `{"files":["database/migrations/0003_create_c.sql"],"next":""}`)
}

func TestACommandShowsItsFlagsWithH(t *testing.T) {
	emptyFolder(t)
	command("openapi -h").fails(t, 0, "-output", "-json")
	command("openapi --nope").fails(t, 2, "flag provided but not defined: -nope")
}

func TestWithJSONAnErrorIsAJSONObject(t *testing.T) {
	emptyFolder(t)

	got := command("make migration --json").run(t)
	if got.code != 2 || got.errs != "" {
		t.Errorf("make migration --json = %d, errors %q, want 2 and the output alone", got.code, got.errs)
	}

	got.prints(t, `^{"error":"usage: orbel make migration <name>, such as create_posts"}`+"\n$")
}
