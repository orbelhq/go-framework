package console_test

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"
)

func read(t *testing.T, name string) string {
	t.Helper()

	content, err := fs.ReadFile(os.DirFS("."), name)
	if err != nil {
		t.Fatal(err)
	}

	return string(content)
}

func TestVersionNewCopiesTheLastVersion(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/v1.go", "package routes\n\n// V1 is version 1 of the API: every route is served under /v1.\n"+
		"func V1(r *orbel.Router, app *orbel.App) {\n\tuserRoutes(r, app)\n}\n")
	expectOutput(t, []string{"version", "new"}, 0, "Created: routes/v2.go\n"+
		"Updated: routes/api.go\nChange in routes/v2.go only what breaks clients; v1 keeps working.\n")
	hasText(t, map[string][]string{
		"routes/v2.go": {"^package routes\n\n// V2 is version 2 of the API: every route is served under /v2.\n" +
			"func V2(r *orbel.Router, app *orbel.App) {\n\tuserRoutes(r, app)\n}\n$"},
		"routes/api.go": {"app.Version(1, V1)\n\tapp.Version(2, V2)\n"},
	})
	expectOutput(t, []string{"version", "new", "-json"}, 0, `{"files":["routes/v3.go","routes/api.go"],`+
		`"next":"Change in routes/v3.go only what breaks clients; v2 keeps working."}`+"\n")
}

func TestANewVersionCallsTheRoutesOfTheLastOne(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/v1.go", "package routes\n\nimport (\n\t\"time\"\n\n\torbel \"github.com/orbelhq/go-framework\"\n"+
		"\t_ \"modernc.org/sqlite\"\n\n\t\"app/internal/users\"\n)\n\nimport \"example.com/clock/v2\"\n\n"+
		"// V1 is version 1.\nfunc V1(r *orbel.Router, app *orbel.App) {\n\tuserRoutes(r.Public().Router, app)\n}\n\n"+
		"// userRoutes declares the routes of the users.\nfunc userRoutes(r *orbel.Router, app *orbel.App) {\n"+
		"\tusers.NewHandler(app.Storage()).At(time.Now(), clock.Now())\n}\n")
	expect(t, []string{"version", "new"}, nil, 0)
	hasText(t, map[string][]string{"routes/v2.go": {
		"^package routes\n\nimport (\n\torbel \"github.com/orbelhq/go-framework\"\n\t_ \"modernc.org/sqlite\"\n)\n\n" +
			"// V2 is version 2.\nfunc V2(r *orbel.Router, app *orbel.App) {\n\tuserRoutes(r.Public().Router, app)\n}\n$",
	}})
}

func TestVersionNewNeedsAVersionToCopy(t *testing.T) {
	t.Chdir(t.TempDir())
	expect(t, []string{"version", "new"}, nil, 1, "routes/api.go: no such file")
	project(t)
	file(t, "routes/notes.go", "package routes\n")
	folder(t, "routes/v2.go", 0o750)
	expect(t, []string{"version", "new"}, nil, 1, "is a directory")
}

func TestVersionNewStopsOnCodeThatIsNotGo(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/v1.go", "package routes\n\nfunc V1( {\n")
	expect(t, []string{"version", "new"}, nil, 1, "^routes/v1.go:3:10: ")
}

func TestVersionNewStopsOnAMissingV1OrAPIFile(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/v1.go", "package routes\n")
	expectOutput(t, []string{"version", "new"}, 1, "routes/v1.go has no func V1\n")
	file(t, "routes/v1.go", "package routes\n\nfunc V1() {}\n")
	remove(t, "routes/api.go")
	expect(t, []string{"version", "new"}, nil, 1, "api.go")
}

// deprecationProject is a project with the versions 1 and 2, whose routes/api.go imports in a block.
func deprecationProject(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/api.go", "package routes\n\nimport (\n\torbel \"github.com/orbelhq/go-framework\"\n)\n\n"+
		"func API() *orbel.App {\n\tapp := orbel.New(cfg)\n\tapp.Version(1, V1)\n\tapp.Version(2, V2)\n\n\treturn app\n}\n")
}

func TestVersionDeprecateAnnouncesTheDates(t *testing.T) {
	deprecationProject(t)
	since := "time.Date(" + time.Now().UTC().Format("2006, 1, 2") + ", 0, 0, 0, 0, time.UTC)"
	expectOutput(t, []string{"version", "deprecate", "1"}, 0,
		"Updated: routes/api.go\nEvery v1 response now carries the Deprecation header.\n")
	hasText(t, map[string][]string{"routes/api.go": {
		"\t\"time\"\n", "app.Version(1, V1)\n\tapp.Deprecate(1, " + since + ", time.Time{})\n\tapp.Version(2, V2)",
	}})
	expectOutput(t, []string{"version", "deprecate", "-sunset=2027-07-01", "-json", "1"}, 0,
		`{"files":["routes/api.go"],"next":"Every v1 response now carries the Deprecation header`+
			` and Sunset 2027-07-01."}`+"\n")

	if got := read(t, "routes/api.go"); strings.Count(got, "app.Deprecate(") != 1 ||
		!strings.Contains(got, "app.Deprecate(1, "+since+", time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC))") {
		t.Errorf("routes/api.go = %s", got)
	}
}

func TestVersionDeprecateImportsTimeOnce(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	expect(t, []string{"version", "deprecate", "1"}, nil, 0)
	hasText(t, map[string][]string{"routes/api.go": {"^package routes\n\nimport \"time\"\n"}})
	expect(t, []string{"version", "deprecate", "1"}, nil, 0)

	if got := read(t, "routes/api.go"); strings.Count(got, `"time"`) != 1 {
		t.Errorf("routes/api.go = %s", got)
	}
}

func TestVersionDeprecateNeedsAKnownVersionAndADate(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)

	for _, test := range []struct {
		args, want string
		code       int
	}{
		{"version deprecate", "give the version to deprecate", 2},
		{"version deprecate 3", "routes/api.go has no app.Version(3, ...) line", 1},
		{"version deprecate -sunset=1st-of-July 1", "give the sunset date as YYYY-MM-DD", 1},
		{"version deprecate -sunset=2027-13-01 1", "month out of range", 1},
		{"version deprecate -until=2027-07-01 1", "flag provided but not defined: -until", 2},
	} {
		expect(t, strings.Fields(test.args), nil, test.code, test.want)
	}

	file(t, "routes/api.go", "packag routes\n\tapp.Version(1, V1)\n")
	expect(t, []string{"version", "deprecate", "1"}, nil, 1, "expected")
	remove(t, "routes/api.go")
	expect(t, []string{"version", "deprecate", "1"}, nil, 1, "api.go")
}
