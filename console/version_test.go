package console_test

import (
	"testing"
	"time"
)

func TestVersionNewOpensTheNextVersion(t *testing.T) {
	inShop(t, "\t// app.Versions(9) once it is ready\n\tapp.Seeds()\n")
	command("version new").passes(t, "^Updated: bootstrap/app.go\n"+
		"v2 answers as v1: write func RoutesV2 in a domain that changes, then run go generate ./... v1 keeps working.\n$")
	command("version new --json").passes(t, `{"files":["bootstrap/app.go"],"next":"v3 answers as v2: `)
	holds(t, "bootstrap/app.go", "{\n\tapp.Versions(3)\n\n\t// app.Versions(9) once it is ready\n\tapp.Seeds()\n}")
}

func TestVersionNewNeedsAFileItCanChange(t *testing.T) {
	emptyFolder(t)
	command("version new").fails(t, 1, "bootstrap/app.go: no such file")
	inShop(t, "\tapp.Versions(last)\n\tother.app.Versions(1)\n")
	command("version new").fails(t, 1, "app.Versions(last) of bootstrap/app.go takes a number")
	file(t, "bootstrap/app.go", "package bootstrap\n")
	command("version new").fails(t, 1, "bootstrap/app.go has no func configure(app *orbel.App)")
}

func TestVersionDeprecateAnnouncesTheDates(t *testing.T) {
	inShop(t, "\tapp.Versions(2)\n\tapp.Seeds()\n")

	since := "time.Date(" + time.Now().UTC().Format("2006, 1, 2") + ", 0, 0, 0, 0, time.UTC)"

	command("version deprecate 1").passes(t,
		"^Updated: bootstrap/app.go\nEvery v1 response now carries the Deprecation header.\n$")
	holds(t, "bootstrap/app.go", "import (\n\t\"time\"\n\n\torbel ",
		"\tapp.Versions(2)\n\tapp.Deprecate(1, "+since+", time.Time{})\n\tapp.Seeds()\n")
	command("version deprecate 1 --sunset=2027-07-01 --json").passes(t,
		`"next":"Every v1 response now carries the Deprecation header and Sunset 2027-07-01."}`)
	holds(t, "bootstrap/app.go", "import (\n\t\"time\"\n\n\torbel ",
		"\n\tapp.Deprecate(1, "+since+", time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC))\n\tapp.Seeds()\n")
}

func TestVersionDeprecateOpensTheVersionThatItNames(t *testing.T) {
	inShop(t, one)
	command("version deprecate 1").passes(t)
	holds(t, "bootstrap/app.go", "{\n\tapp.Versions(1)\n\tapp.Deprecate(1, ")
}

func TestVersionDeprecateKeepsTheDateOfTheFirstTime(t *testing.T) {
	inShop(t, "\tapp.Versions(1)\n\tapp.Deprecate(1, launch, time.Time{})\n")
	command("version deprecate --sunset=2027-07-01 1").passes(t)
	holds(t, "bootstrap/app.go", "\tapp.Deprecate(1, launch, time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC))\n")
}

func TestVersionDeprecateNeedsAKnownVersionAndADate(t *testing.T) {
	inShop(t, one)
	command("version deprecate").fails(t, 2, "give the version to deprecate")
	command("version deprecate 0").fails(t, 1, "the last version is 1: give a version of the API")
	command("version deprecate 3").fails(t, 1, "the last version is 1: give a version of the API")
	command("version deprecate 1 --sunset=2027-13-01").fails(t, 2, "as YYYY-MM-DD: --sunset=2027-07-01")
	file(t, "bootstrap/app.go", appFile("\tapp.Versions(last)\n"))
	command("version deprecate 1").fails(t, 1, "app.Versions(last) of bootstrap/app.go takes a number")
	emptyFolder(t)
	command("version deprecate 1").fails(t, 1, "bootstrap/app.go: no such file")
}

func TestVersionDeprecateImportsTimeWithoutABlock(t *testing.T) {
	inShop(t, one)
	file(t, "bootstrap/app.go", "package bootstrap\n\nfunc configure(app *orbel.App) { app.Versions(1) }\n")
	command("version deprecate 1").passes(t)
	holds(t, "bootstrap/app.go", "package bootstrap\n\nimport \"time\"\n")
}

func TestAFileThatAnEditBreaksIsNotWritten(t *testing.T) {
	inShop(t, "\tprintln(app.Versions(1))\n")
	command("version deprecate 1").fails(t, 1, "bootstrap/app.go: ")
	holds(t, "bootstrap/app.go", "\tprintln(app.Versions(1))\n}\n")
}
