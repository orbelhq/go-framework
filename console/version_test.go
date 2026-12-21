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

	if out, code := run(t, []string{"version", "new"}, nil); code != 0 || out != "Created: routes/v2.go\n"+
		"Updated: routes/api.go\nChange in routes/v2.go only what breaks clients; v1 keeps working.\n" {
		t.Fatalf("version new = %d %s", code, out)
	}

	if got := read(t, "routes/v2.go"); got != "package routes\n\n// V2 is version 2 of the API: every route is "+
		"served under /v2.\nfunc V2(r *orbel.Router, app *orbel.App) {\n\tuserRoutes(r, app)\n}\n" {
		t.Errorf("routes/v2.go = %s", got)
	}

	if got := read(t, "routes/api.go"); !strings.Contains(got, "app.Version(1, V1)\n\tapp.Version(2, V2)\n") {
		t.Errorf("routes/api.go = %s", got)
	}

	if out, code := run(t, []string{"version", "new", "-json"}, nil); code != 0 || out != `{"files":["routes/v3.go",`+
		`"routes/api.go"],"next":"Change in routes/v3.go only what breaks clients; v2 keeps working."}`+"\n" {
		t.Errorf("version new -json = %d %s", code, out)
	}
}

func TestVersionNewNeedsAVersionToCopy(t *testing.T) {
	t.Chdir(t.TempDir())

	if out, code := run(t, []string{"version", "new"}, nil); code != 1 || !strings.HasPrefix(out, "no routes/v1.go") {
		t.Errorf("version new = %d %s", code, out)
	}

	project(t)
	file(t, "routes/notes.go", "package routes\n")

	if err := os.Mkdir("routes/v2.go", 0o750); err != nil {
		t.Fatal(err)
	}

	if out, code := run(t, []string{"version", "new"}, nil); code != 1 || !strings.Contains(out, "is a directory") {
		t.Errorf("version new = %d %s", code, out)
	}
}

func TestVersionNewStopsOnCodeThatIsNotGo(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/v1.go", "package routes\n\nfunc V1( {\n")

	if out, code := run(t, []string{"version", "new"}, nil); code != 1 || !strings.HasPrefix(out, "routes/v1.go:3:10: ") {
		t.Errorf("version new = %d %s", code, out)
	}

	file(t, "routes/v1.go", "package routes\n")

	if out, code := run(t, []string{"version", "new"}, nil); code != 1 || out != "routes/v1.go has no func V1\n" {
		t.Errorf("version new = %d %s", code, out)
	}

	file(t, "routes/v1.go", "package routes\n\nfunc V1() {}\n")

	if err := os.Remove("routes/api.go"); err != nil {
		t.Fatal(err)
	}

	if out, code := run(t, []string{"version", "new"}, nil); code != 1 || !strings.Contains(out, "api.go") {
		t.Errorf("version new = %d %s", code, out)
	}
}

func TestVersionDeprecateAnnouncesTheDates(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/api.go", "package routes\n\nimport (\n\torbel \"github.com/orbelhq/go-framework\"\n)\n\n"+
		"func API() *orbel.App {\n\tapp := orbel.New(cfg)\n\tapp.Version(1, V1)\n\tapp.Version(2, V2)\n\n\treturn app\n}\n")
	today := time.Now().UTC()
	since := "time.Date(" + today.Format("2006, 1, 2") + ", 0, 0, 0, 0, time.UTC)"

	if out, code := run(t, []string{"version", "deprecate", "1"}, nil); code != 0 ||
		out != "Updated: routes/api.go\nEvery v1 response now carries the Deprecation header.\n" {
		t.Fatalf("version deprecate = %d %s", code, out)
	}

	if got := read(t, "routes/api.go"); !strings.Contains(got, "\t\"time\"\n") ||
		!strings.Contains(got, "app.Version(1, V1)\n\tapp.Deprecate(1, "+since+", time.Time{})\n\tapp.Version(2, V2)") {
		t.Errorf("routes/api.go = %s", got)
	}

	out, code := run(t, []string{"version", "deprecate", "-sunset=2027-07-01", "-json", "1"}, nil)

	if code != 0 || out != `{"files":["routes/api.go"],"next":"Every v1 response now carries the Deprecation header`+
		` and Sunset 2027-07-01."}`+"\n" {
		t.Errorf("version deprecate -json = %d %s", code, out)
	}

	if got := read(t, "routes/api.go"); strings.Count(got, "app.Deprecate(") != 1 ||
		!strings.Contains(got, "app.Deprecate(1, "+since+", time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC))") {
		t.Errorf("routes/api.go = %s", got)
	}
}

func TestVersionDeprecateImportsTimeOnce(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)

	if _, code := run(t, []string{"version", "deprecate", "1"}, nil); code != 0 {
		t.Fatal(code)
	}

	if got := read(t, "routes/api.go"); !strings.HasPrefix(got, "package routes\n\nimport \"time\"\n") {
		t.Errorf("routes/api.go = %s", got)
	}

	if _, code := run(t, []string{"version", "deprecate", "1"}, nil); code != 0 {
		t.Fatal(code)
	}

	if got := read(t, "routes/api.go"); strings.Count(got, `"time"`) != 1 {
		t.Errorf("routes/api.go = %s", got)
	}
}

func TestVersionDeprecateNeedsAKnownVersionAndADate(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)

	for args, want := range map[string]string{
		"version deprecate":                       "give the version to deprecate",
		"version deprecate 3":                     "routes/api.go has no app.Version(3, ...) line",
		"version deprecate -sunset=1st-of-July 1": "give the sunset date as YYYY-MM-DD",
		"version deprecate -sunset=2027-13-01 1":  "month out of range",
		"version deprecate -until=2027-07-01 1":   "flag provided but not defined: -until",
	} {
		if out, code := run(t, strings.Fields(args), nil); code == 0 || !strings.Contains(out, want) {
			t.Errorf("%s = %d %s", args, code, out)
		}
	}

	file(t, "routes/api.go", "packag routes\n\tapp.Version(1, V1)\n")

	if out, code := run(t, []string{"version", "deprecate", "1"}, nil); code != 1 || !strings.Contains(out, "expected") {
		t.Errorf("version deprecate = %d %s", code, out)
	}

	if err := os.Remove("routes/api.go"); err != nil {
		t.Fatal(err)
	}

	if out, code := run(t, []string{"version", "deprecate", "1"}, nil); code != 1 || !strings.Contains(out, "api.go") {
		t.Errorf("version deprecate = %d %s", code, out)
	}
}
