package console_test

import (
	"os"
	"strings"
	"testing"
)

// one is the body of the API of a project with one version and one domain.
const one = "\tapp.Version(1, orders.Routes(app))\n"

func TestMakeResourceWritesADomainItsTestAndItsTable(t *testing.T) {
	inShop(t, one)
	command("make resource ProductLine name:string price:number owner_id:integer").passes(t,
		"^Created: internal/productlines/routes.go\nCreated: internal/productlines/handler.go\n"+
			"Created: internal/productlines/params.go\nCreated: internal/productlines/response.go\n"+
			"Created: internal/productlines/service.go\nCreated: internal/productlines/product_line.go\n"+
			"Created: tests/feature/productlines/productlines_test.go\n"+
			"Created: database/migrations/0001_create_product_lines.sql\n"+
			"Updated: bootstrap/routes.go\nCreate its table: orbel migrate\n$")
	holds(t, "bootstrap/routes.go", "\n\n\t\"shop/internal/productlines\"\n)",
		"\tapp.Version(1, orders.Routes(app),\n\t\tproductlines.Routes(app))\n")
	holds(t, "internal/productlines/routes.go",
		`orbel.Get("/product-lines/{id:int}", handler.Show).Summary("Show a product line")`)
	holds(t, "internal/productlines/product_line.go", "OwnerID int     `json:\"owner_id\"`")
	holds(t, "tests/feature/productlines/productlines_test.go", `path = "/v1/product-lines"`, `"shop/bootstrap"`)
}

func TestMakeResourceAnswersInJSON(t *testing.T) {
	inShop(t, one)
	command("make resource Tag name:string --json").passes(t, `{"files":["internal/tags/routes.go",`,
		`"bootstrap/routes.go"],"next":"Create its table: orbel migrate"}`)
}

func TestMakeResourceWritesTheTypeOfEachField(t *testing.T) {
	inShop(t, one)
	command("make resource Entry title:string mail:email link:url code:uuid day:date seen_at:datetime stock:integer " +
		"price:number live:boolean").passes(t)
	holds(t, "internal/entries/params.go", "import \"time\"\n",
		"Title  string    `json:\"title\" validate:\"required,min=1,max=255\"`",
		"Mail   string    `json:\"mail\" validate:\"required,email,max=254\"`",
		"Link   string    `json:\"link\" validate:\"required,url,max=2048\"`",
		"SeenAt time.Time `json:\"seen_at\" validate:\"required\"`",
		"Price  *float64   `json:\"price,omitzero\"`", "Live   *bool      `json:\"live,omitzero\"`")
	holds(t, "database/migrations/0001_create_entries.sql", `CREATE TABLE "entries" (`,
		"\n    id INTEGER PRIMARY KEY AUTOINCREMENT,", "\n    \"title\" VARCHAR(255) NOT NULL,", "\"link\" TEXT NOT NULL",
		`"code" VARCHAR(36)`, `"day" VARCHAR(10)`, `"seen_at" DATETIME`, `"stock" BIGINT`, `"price" DOUBLE PRECISION`,
		"\"live\" BOOLEAN NOT NULL\n);\n")
}

func TestMakeResourceWritesTheTableOfTheDatabase(t *testing.T) {
	for url, want := range map[string][]string{
		"postgres://localhost/shop": {"GENERATED ALWAYS AS IDENTITY", `"seen_at" TIMESTAMPTZ`},
		"mysql://localhost/shop":    {"AUTO_INCREMENT", "`seen_at` DATETIME(6)"},
	} {
		inShop(t, one)
		t.Setenv("DATABASE_URL", url)
		command("make resource Tag seen_at:datetime").passes(t)
		holds(t, "database/migrations/0001_create_tags.sql", want...)
	}
}

func TestMakeResourceIsRoutedByTheLastVersion(t *testing.T) {
	inShop(t, "\tapp.Version(1)\n\tapp.Version(2)\n")
	command("make resource Tag name:string").passes(t)
	holds(t, "bootstrap/routes.go", "\tapp.Version(1)\n\tapp.Version(2,\n\t\ttags.Routes(app))\n")
	holds(t, "tests/feature/tags/tags_test.go", `"/v2/tags"`)
}

func TestMakeResourceImportsAfterTheDomainsOfTheProject(t *testing.T) {
	inShop(t, one)
	command("make resource Tag name:string").passes(t)
	command("make resource Book name:string").passes(t)
	holds(t, "bootstrap/routes.go", "\t\"shop/internal/books\"\n\t\"shop/internal/tags\"\n)",
		"\tapp.Version(1, orders.Routes(app),\n\t\ttags.Routes(app),\n\t\tbooks.Routes(app))\n")
}

func TestMakeResourceImportsWithoutABlock(t *testing.T) {
	inShop(t, one)
	file(t, "bootstrap/routes.go", "package bootstrap\n\nfunc API(app *orbel.App) { app.Version(1) }\n")
	command("make resource Tag name:string").passes(t)
	holds(t, "bootstrap/routes.go", "package bootstrap\n\nimport \"shop/internal/tags\"\n")
}

func TestMakeResourceRefusesWhatNoCodeCanHold(t *testing.T) {
	inShop(t, one)

	for words, want := range map[string]string{
		"": "is no name of a model", "tag name:string": "is no name of a model",
		"Service name:string": "taken by the framework",
		"Tag":                 "give one field",
		"Tag name:text":       "as name:type, with string, email, url,",
		"Tag id:integer":      "is no name of a field", "Tag data:string": "is no name of a field",
		"Tag name:string name:date": "two fields have the same name", "Item name:string": "vague",
		"EnterpriseCustomerAccount name:string": "24 characters",
	} {
		command("make resource "+words).fails(t, 2, want, "Usage: orbel make resource Product name:string price:number")
	}
}

func TestAModelMayHaveTheNameOfAWordOfGo(t *testing.T) {
	inShop(t, one)
	command("make resource Type name:string").passes(t)
	holds(t, "internal/types/handler.go", "stored, err := h.service.Find(r.Context(), in.ID)")
	command("make resource User name:string").passes(t)
	holds(t, "internal/users/routes.go", `Summary("Show a user")`)
	command("make resource Invoice name:string").passes(t)
	holds(t, "internal/invoices/routes.go", `Summary("Show an invoice")`)
}

func TestMakeResourceWritesNothingItCannotFinish(t *testing.T) {
	for name, content := range map[string]string{
		"bootstrap/routes.go": "package bootstrap\n\nfunc API() {\n\tbroken(\n}\n", "go.mod": "go 1.26.0\n",
		".env":                 "DATABASE_URL=oracle:x\n",
		"internal/tags/tag.go": "package tags\n", "tests/feature/tags/tags_test.go": "package tags_test\n",
	} {
		inShop(t, one)
		file(t, name, content)
		command("make resource Tag name:string").fails(t, 1)

		if _, err := os.Stat("internal/tags/routes.go"); err == nil {
			t.Errorf("make resource wrote a domain with %s = %q", name, content)
		}
	}
}

func TestMakeResourceNeedsAProject(t *testing.T) {
	emptyFolder(t)
	command("make resource Tag name:string").fails(t, 1, "bootstrap/routes.go: no such file")
	file(t, "bootstrap/routes.go", routesFile(one))
	command("make resource Tag name:string").fails(t, 1, "go.mod: no such file")
	file(t, "go.mod", "module \"shop\"\n")
	file(t, "internal", "")
	command("make resource Tag name:string").fails(t, 1, "internal")
}

func TestMakeResourceNamesTheVersionItCannotChange(t *testing.T) {
	inShop(t, "\tapp.Version(1, domains(app)...)\n")
	command("make resource Tag name:string").fails(t, 1, "takes a list: add tags.Routes(app) to it")
	inShop(t, "")
	command("make resource Tag name:string").fails(t, 1,
		"bootstrap/routes.go has no app.Version(1, users.Routes(app)) line")
}

func TestMakeResourceReadsTheModuleOfTheProject(t *testing.T) {
	inShop(t, one)
	file(t, "go.mod", "// The API.\nmodule \"example.com/shop\"\n")
	command("make resource Tag name:string").passes(t)

	if code := read(t, "bootstrap/routes.go"); !strings.Contains(code, `"example.com/shop/internal/tags"`) {
		t.Errorf("bootstrap/routes.go:\n%s", code)
	}
}
