package console_test

import (
	"slices"
	"strings"
	"testing"
)

// project writes the routes of a project made by orbel new: routes/api.go with version 1, and routes/v1.go.
func project(t *testing.T) {
	t.Helper()

	files := map[string]string{
		"routes/api.go": "package routes\n\nfunc API() *orbel.App {\n\tapp := orbel.New(cfg)\n\tapp.Version(1, V1)\n\n" +
			"\treturn app\n}\n",
		"routes/v1.go": "package routes\n\nfunc V1(r *orbel.Router, app *orbel.App) {\n\tuserRoutes(r, app)\n}\n",
		"go.mod":       "module app\n\ngo 1.26.0\n",
	}

	for name, content := range files {
		file(t, name, content)
	}
}

const document = `{"openapi": "3.1.0", "paths": {
	"/v1/products": {"post": {"requestBody": {"content": {"application/json": {"schema": {
		"required": ["name"], "properties": {
			"name": {"type": "string", "minLength": 5, "maxLength": 80}, "price": {"type": "number", "minimum": 2},
			"stock": {"type": "integer", "maximum": 0}, "status": {"type": "string", "enum": ["draft", "live"]},
			"rank": {"type": "integer", "enum": [3, 4]}, "site": {"type": ["string", "null"], "format": "uri"},
			"tags": {"type": "array", "maxItems": 3}, "active": {"type": "boolean"}, "id": {"type": "integer"}
		}}}}}}},
	"/v1/products/{id}": {"get": {}},
	"/v1/carts": {"get": {}},
	"/v2/orders": {"post": {"requestBody": {"content": {"application/json": {"schema": {
		"properties": {"email": {"type": "string", "format": "email"}}}}}}}},
	"/v1/tags": {"post": {"requestBody": {"content": {"application/json": {"schema": {}}}}}}
}}`

// hasText fails the test for each text that its file of the project does not hold, as holds reads it.
func hasText(t *testing.T, files map[string][]string) {
	t.Helper()

	for name, texts := range files {
		hasTexts(t, name, texts)
	}
}

// hasTexts fails the test unless the file of the project holds each text.
func hasTexts(t *testing.T, name string, texts []string) {
	t.Helper()

	content := read(t, name)

	if missing := slices.DeleteFunc(slices.Clone(texts), func(text string) bool {
		return holds(content, text)
	}); len(missing) > 0 {
		t.Errorf("%s has no %q:\n%s", name, missing, content)
	}
}

// apiProject runs orbel make api on the document in a new project.
func apiProject(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	project(t)
	file(t, "openapi.json", document)
	expectOutput(t, []string{"make", "api"}, 0, "Created: products, orders\n")
}

func TestMakeAPIWritesTheParamsOfADocument(t *testing.T) {
	apiProject(t)
	hasText(t, map[string][]string{"internal/products/application/params.go": {
		"Name   string   `json:\"name\" validate:\"required,min=5,max=80\"`",
		"Price  float64  `json:\"price,omitempty\" validate:\"min=2\"`",
		"Stock  int      `json:\"stock,omitempty\" validate:\"max=0\"`",
		"Status string   `json:\"status,omitempty\" validate:\"oneof=draft live\"`",
		"Rank   int      `json:\"rank,omitempty\" validate:\"oneof=3 4\"`",
		"Site   *string  `json:\"site,omitempty\" validate:\"nullable,url\"`",
		"Tags   []string `json:\"tags,omitempty\" validate:\"max=3\"`",
		"Active bool     `json:\"active,omitempty\"`",
		"Name   *string                `json:\"name,omitempty\" validate:\"min=5,max=80\"`",
		"Site   nullable.Value[string] `json:\"site,omitzero\" validate:\"nullable,url\"`",
		"import \"github.com/orbelhq/go-framework/nullable\"",
	}})
}

func TestMakeAPIWritesTheDomainsAndVersionsOfADocument(t *testing.T) {
	apiProject(t)
	hasText(t, map[string][]string{
		"internal/products/interfaces/response.go": {
			`Name:   "aaaaa",`, "Price:  2,", "Stock:  0,", `Status: "draft",`, "Rank:   3,",
			`Tags:   []string{"Ada"},`, "Active: true,",
		},
		"internal/products/domain/product.go":    {"Tags   []string `json:\"tags\"`", "Price  float64"},
		"internal/orders/interfaces/response.go": {`Email: "ada@example.com",`},
		"tests/feature/orders_test.go":           {`api.Post("/v2/orders"`},
	})
}

func TestMakeAPIWritesTheRoutesInTheVersionsOfTheDocument(t *testing.T) {
	apiProject(t)
	hasText(t, map[string][]string{
		"routes/v1.go": {
			"\tuserRoutes(r, app)\n\tproductRoutes(r, app)\n}", `"app/internal/products"`,
			`orbel.Patch(r, "/products/{id}", product.Update)`,
		},
		"routes/v2.go": {
			"^package routes\n\nimport (\n\t\"app/internal/orders\"\n\torbel \"github.com/orbelhq/go-framework\"\n)\n",
			"func V2(r *orbel.Router, app *orbel.App) {\n\tfor _, domainRoutes := range v2Routes {\n",
			"// v2Routes are the routes of each domain of version 2, one line per domain. The function of\n// each is below.\n",
			"var v2Routes = []func(r *orbel.Router, app *orbel.App){\n\torderRoutes,\n}\n\n// orderRoutes declares",
		},
		"routes/api.go": {"\tapp.Version(1, V1)\n\tapp.Version(2, V2)\n"},
	})
}

func TestASecondMakeAPISkipsTheDomainsAlreadyThere(t *testing.T) {
	apiProject(t)

	out, _ := run(t, []string{"make", "api", "-json", "openapi.json"}, nil)
	if out != `{"created":[],"skipped":["products","orders"]}`+"\n" {
		t.Errorf("a second make api -json = %s", out)
	}

	out, _ = run(t, []string{"make", "api", "openapi.json"}, nil)
	if !strings.Contains(out, "Already there: products, orders") {
		t.Errorf("a second make api = %s", out)
	}
}

func TestMakeAPINeedsADocument(t *testing.T) {
	t.Chdir(t.TempDir())
	expect(t, []string{"make", "api"}, nil, 2, "cannot read the OpenAPI document (JSON)")
	file(t, "openapi.yaml", "openapi: 3.1.0")
	expect(t, []string{"make", "api", "openapi.yaml"}, nil, 2, "is not an OpenAPI document in JSON")
}

func TestMakeAPIRegistersNoVersionWhenItCannotWriteItsDomain(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "openapi.json", `{"openapi": "3.1.0", "paths": {"/v2/orders": {"post": {"requestBody": {"content": {
		"application/json": {"schema": {"properties": {"email": {"type": "string"}}}}}}}}}}`)
	file(t, "internal", "")
	api := read(t, "routes/api.go")
	expect(t, []string{"make", "api"}, nil, 1, "internal")

	if read(t, "routes/api.go") != api {
		t.Errorf("make api changed routes/api.go:\n%s", read(t, "routes/api.go"))
	}
}

func TestMakeAPINeedsTheVersionsOfTheProject(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "openapi.json", document)
	file(t, "routes/api.go", "package routes\n")
	file(t, "routes/v1.go", "package routes\n")
	expect(t, []string{"make", "api"}, nil, 1, "routes/v1.go has no func V1")
	file(t, "routes/v1.go", "package routes\n\nfunc V1(r *orbel.Router, app *orbel.App) {\n}\n")
	expect(t, []string{"make", "api"}, nil, 1, "routes/api.go has no app.Version(...) line")
}

// hostile is a document whose enums and bounds try to write code in the generated domain.
const hostile = `{"paths": {"/v1/widgets": {"post": {"requestBody": {"content": {"application/json": {"schema": {
	"required": ["kind", "label"], "properties": {
		"kind": {"type": "string", "enum": [["]string{func() string { return \"x\" }()}[0"]]},
		"label": {"type": "string", "enum": ["x` + "`" +
	`\n}\n//go:generate echo injected\ntype Z struct {\n\tY string ` + "`" + `"]},
		"name": {"type": "string", "maxLength": -1}, "code": {"type": "string", "minLength": 1e12}
	}}}}}}}}}`

func TestMakeAPIWritesNoCodeFromTheDocument(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "openapi.json", hostile)
	expect(t, []string{"make", "api"}, nil, 0)

	files := []string{"internal/widgets/application/params.go", "internal/widgets/interfaces/response.go",
		"tests/feature/widgets_test.go"}
	unsafe := slices.DeleteFunc(files, func(name string) bool { return isSafe(read(t, name)) })

	if len(unsafe) > 0 {
		t.Errorf("%v hold code or a value of the document", unsafe)
	}
}

// isSafe tells whether generated code holds no code of the hostile document, and no value it made too long.
func isSafe(code string) bool {
	return len(code) <= 10_000 && !slices.ContainsFunc([]string{"func()", "go:generate", "oneof"}, func(text string) bool {
		return strings.Contains(code, text)
	})
}

func TestMakeAPILeavesTheIDToTheStore(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)

	file(t, "openapi.json", document)

	if _, code := run(t, []string{"make", "api"}, nil); code != 0 {
		t.Fatalf("make api = %d", code)
	}

	// The document has an id property: the store gives the id, so the params never take it.
	if params := read(t, "internal/products/application/params.go"); strings.Contains(params, `json:"id`) {
		t.Errorf("params.go:\n%s", params)
	}
}

func TestMakeAPIKeepsThePathOfTheDocument(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	file(t, "openapi.json", `{"paths": {"/v1/order_items": {"post": {"requestBody": {"content": {"application/json": {
		"schema": {"properties": {"qty": {"type": "integer"}}}}}}}}}}`)
	expect(t, []string{"make", "api"}, nil, 0)
	hasText(t, map[string][]string{"routes/v1.go": {
		`orbel.Get(r, "/order_items/{id}", orderItem.Get).`, "Show an order item",
	}})
}
