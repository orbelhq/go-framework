package console_test

import (
	"testing"
	"time"
)

func TestVersionNewCopiesTheDomainsOfTheLastVersion(t *testing.T) {
	inShop(t, "\t// app.Version(9) once it is ready\n\tapp.Version(1, users.Routes(app),\n\t\ttags.Routes(app))\n")
	command("version new").passes(t, "^Updated: bootstrap/routes.go\n"+
		"In version 2, replace only the domains that break clients; version 1 keeps working.\n$")
	command("version new --json").passes(t, `{"files":["bootstrap/routes.go"],"next":"In version 3, `)
	holds(t, "bootstrap/routes.go",
		"tags.Routes(app))\n\tapp.Version(2, users.Routes(app),\n\t\ttags.Routes(app))\n\tapp.Version(3, ")
}

func TestVersionNewKeepsAListOfDomains(t *testing.T) {
	inShop(t, "\tapp.Version(1, domains(app)...)\n\tapp.Deprecate(1, since, sunset)\n\tapp.Seeds()\n")
	command("version new").passes(t)
	holds(t, "bootstrap/routes.go", "sunset)\n\tapp.Version(2, domains(app)...)\n\tapp.Seeds()\n")
}

func TestVersionNewNeedsAVersionToCopy(t *testing.T) {
	emptyFolder(t)
	command("version new").fails(t, 1, "bootstrap/routes.go: no such file")
	inShop(t, "\tapp.Version(first)\n\tother.app.Version(1)\n")
	command("version new").fails(t, 1, "bootstrap/routes.go has no app.Version")
}

func TestVersionDeprecateAnnouncesTheDates(t *testing.T) {
	inShop(t, "\tapp.Version(1, users.Routes(app))\n\tapp.Version(2)\n")

	since := "time.Date(" + time.Now().UTC().Format("2006, 1, 2") + ", 0, 0, 0, 0, time.UTC)"

	command("version deprecate 1").passes(t,
		"^Updated: bootstrap/routes.go\nEvery v1 response now carries the Deprecation header.\n$")
	holds(t, "bootstrap/routes.go", "import (\n\t\"time\"\n\n\torbel ",
		"app.Version(1, users.Routes(app))\n\tapp.Deprecate(1, "+since+", time.Time{})\n\tapp.Version(2)\n")
	command("version deprecate 1 --sunset=2027-07-01 --json").passes(t,
		`"next":"Every v1 response now carries the Deprecation header and Sunset 2027-07-01."}`)
	holds(t, "bootstrap/routes.go", "import (\n\t\"time\"\n\n\torbel ",
		"\n\tapp.Deprecate(1, "+since+", time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC))\n\tapp.Version(2)\n")
}

func TestVersionDeprecateKeepsTheDateOfTheFirstTime(t *testing.T) {
	inShop(t, "\tapp.Version(1)\n\tapp.Deprecate(1, launch, time.Time{})\n")
	command("version deprecate --sunset=2027-07-01 1").passes(t)
	holds(t, "bootstrap/routes.go", "\tapp.Deprecate(1, launch, time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC))\n")
}

func TestVersionDeprecateNeedsAKnownVersionAndADate(t *testing.T) {
	inShop(t, "\tapp.Version(1)\n")
	command("version deprecate").fails(t, 2, "give the version to deprecate")
	command("version deprecate 0").fails(t, 1, "bootstrap/routes.go has no app.Version(0, ...) line")
	command("version deprecate 3").fails(t, 1, "bootstrap/routes.go has no app.Version(3, ...) line")
	command("version deprecate 1 --sunset=2027-13-01").fails(t, 2, "as YYYY-MM-DD: --sunset=2027-07-01")
	emptyFolder(t)
	command("version deprecate 1").fails(t, 1, "bootstrap/routes.go: no such file")
}

func TestVersionDeprecateImportsTimeWithoutABlock(t *testing.T) {
	inShop(t, one)
	file(t, "bootstrap/routes.go", "package bootstrap\n\nfunc API(app *orbel.App) { app.Version(1) }\n")
	command("version deprecate 1").passes(t)
	holds(t, "bootstrap/routes.go", "package bootstrap\n\nimport \"time\"\n")
}

func TestARouteFileThatAnEditBreaksIsNotWritten(t *testing.T) {
	inShop(t, "\tprintln(app.Version(1))\n")
	command("version new").fails(t, 1, "bootstrap/routes.go: ")
	holds(t, "bootstrap/routes.go", "\tprintln(app.Version(1))\n}\n")
}
