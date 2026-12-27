package console_test

import (
	"os"
	"testing"
)

// appOf is the bootstrap/app.go of a project with this body.
func appOf(body string) string {
	return "package bootstrap\n\nimport orbel \"github.com/orbelhq/go-framework/v3\"\n\n" +
		"// configure adds what the project needs.\nfunc configure(app *orbel.App) {\n" + body + "}\n"
}

func TestMakeSeedWritesASeedAndItsLine(t *testing.T) {
	inShop(t, one)
	file(t, "bootstrap/app.go", appOf("\tapp.Versions(1)\n"))
	command("make seed order_lines").passes(t, "^Created: database/seeds/order_lines.go\nUpdated: bootstrap/app.go\n"+
		"Write its rows, then run orbel db seed.\n$")
	holds(t, "database/seeds/order_lines.go", "package seeds\n",
		"func OrderLines(ctx context.Context, seeder *store.Seeder) error {\n", `seeder.Add("order_lines", 0, `)
	holds(t, "bootstrap/app.go", "import \"shop/database/seeds\"\n",
		"func configure(app *orbel.App) {\n\tapp.Seeds(seeds.OrderLines)\n\n\tapp.Versions(1)\n}\n")
}

func TestMakeSeedRunsAfterTheOthers(t *testing.T) {
	inShop(t, one)
	file(t, "bootstrap/app.go", appOf("\tapp.Versions(1)\n"))
	command("make seed users").passes(t)
	command("make seed orders --json").passes(t, `^{"files":["database/seeds/orders.go","bootstrap/app.go"],`+
		`"next":"Write its rows, then run orbel db seed."}`+"\n$")
	holds(t, "bootstrap/app.go", "import \"shop/database/seeds\"\n\nimport orbel ",
		"\tapp.Seeds(seeds.Users,\n\t\tseeds.Orders)\n")
}

func TestMakeSeedImportsItsPackageAfterThoseOfTheProject(t *testing.T) {
	inShop(t, one)

	for imports, want := range map[string]string{
		"\t\"time\"\n": "import (\n\t\"time\"\n\n\t\"shop/database/seeds\"\n)\n",
		"\t\"time\"\n\n\t\"shop/bootstrap/middleware\"\n": "\"time\"\n\n" +
			"\t\"shop/bootstrap/middleware\"\n\t\"shop/database/seeds\"\n)\n",
	} {
		file(t, "bootstrap/app.go", "package bootstrap\n\nimport (\n"+imports+")\n\nfunc configure() {\n}\n")
		command("make seed orders").passes(t)
		holds(t, "bootstrap/app.go", want)

		if err := os.RemoveAll("database/seeds"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMakeSeedRefusesWhatIsNoNameOfRows(t *testing.T) {
	inShop(t, one)

	for _, name := range []string{"", "Orders", "../orders", "orders_test", "items"} {
		command("make seed "+name).fails(t, 2, "is no name of a seed", "Usage: orbel make seed orders")
	}
}

func TestMakeSeedWritesNothingItCannotFinish(t *testing.T) {
	emptyFolder(t)
	file(t, "go.mod", "module shop\n")
	command("make seed orders").fails(t, 1, "bootstrap/app.go: no such file")

	for body, want := range map[string]string{
		"package bootstrap\n":           "bootstrap/app.go has no func configure(app *orbel.App)",
		"package bootstrap\n\nbroken\n": "bootstrap/app.go:3:1",
		appOf("\tapp.Seeds(all...)\n"):  "app.Seeds(all, ...) of bootstrap/app.go takes a list: add seeds.Orders to it",
	} {
		file(t, "bootstrap/app.go", body)
		command("make seed orders").fails(t, 1, want)
	}

	file(t, "go.mod", "go 1.26.0\n")
	command("make seed orders").fails(t, 1, "go.mod names no module")
	file(t, "database/seeds/orders.go", "package seeds\n")
	command("make seed orders").fails(t, 1, "database/seeds/orders.go exists already: nothing was written")
}
