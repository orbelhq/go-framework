package console_test

import (
	"os"
	"strings"
	"testing"
)

// project writes the routes of a project made by orbel new: routes/api.go with version 1, and routes/v1.go.
func project(t *testing.T) {
	t.Helper()

	files := map[string]string{
		"routes/api.go": "package routes\n\nfunc API() *orbel.App {\n\tapp := orbel.New()\n\tapp.Version(1, V1)\n\n" +
			"\treturn app\n}\n",
		"routes/v1.go": "package routes\n\nfunc V1(r *orbel.Router, app *orbel.App) {\n\tuserRoutes(r, app)\n}\n",
	}

	if err := os.Mkdir("routes", 0o750); err != nil {
		t.Fatal(err)
	}

	for name, content := range files {
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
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

func TestMakeAPIWritesTheDomainsOfADocument(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)

	if err := os.WriteFile("openapi.json", []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}

	if out, code := run(t, []string{"make", "api"}, nil); code != 0 || out != "Created: products, orders\n" {
		t.Fatalf("make:api = %d %s", code, out)
	}

	files := map[string][]string{
		"internal/products/params.go": {
			"Name   string   `json:\"name\" validate:\"required,min=5,max=80\"`",
			"Price  float64  `json:\"price,omitempty\" validate:\"min=2\"`",
			"Stock  int      `json:\"stock,omitempty\" validate:\"max=0\"`",
			"Status string   `json:\"status,omitempty\" validate:\"oneof=draft live\"`",
			"Rank   int      `json:\"rank,omitempty\" validate:\"oneof=3 4\"`",
			"Site   *string  `json:\"site,omitempty\" validate:\"nullable,url\"`",
			"Tags   []string `json:\"tags,omitempty\" validate:\"max=3\"`",
			"Active bool     `json:\"active,omitempty\"`",
			"Name   *string               `json:\"name,omitempty\" validate:\"min=5,max=80\"`",
			"Site   data.Nullable[string] `json:\"site,omitzero\" validate:\"nullable,url\"`",
			"import \"github.com/orbelhq/go-framework/data\"",
		},
		"routes/products.go": {"Input(products.CreateParams{})", "Input(products.UpdateParams{})"},
		"internal/products/response.go": {
			`Name:   "aaaaa",`, "Price:  2,", "Stock:  0,", `Status: "draft",`, "Rank:   3,",
			`Tags:   []string{"Ada"},`, "Active: true,",
		},
		"internal/products/product.go":   {"Tags   []string `json:\"tags\"`", "Price  float64"},
		"internal/orders/response.go":    {`Email: "ada@example.com",`},
		"internal/orders/orders_test.go": {`api.Post("/v2/orders"`},
		"routes/v1.go":                   {"\tuserRoutes(r, app)\n\tproductRoutes(r, app)\n}"},
		"routes/v2.go":                   {"func V2(r *orbel.Router, app *orbel.App) {\n\torderRoutes(r, app)\n}"},
		"routes/api.go":                  {"\tapp.Version(1, V1)\n\tapp.Version(2, V2)\n"},
	}

	root, _ := os.OpenRoot(".")

	for file, wants := range files {
		content, err := root.ReadFile(file)

		for _, want := range wants {
			if err != nil || !strings.Contains(string(content), want) {
				t.Errorf("%s has no %s:\n%s", file, want, content)
			}
		}
	}

	if out, _ := run(t, []string{"make", "api", "-json", "openapi.json"}, nil); out != `{"created":[],"skipped":["products","orders"]}`+"\n" {
		t.Errorf("a second make:api = %s", out)
	}

	if out, _ := run(t, []string{"make", "api", "openapi.json"}, nil); !strings.Contains(out, "Already there: products, orders") {
		t.Errorf("a second make:api = %s", out)
	}
}

func TestMakeAPINeedsADocument(t *testing.T) {
	t.Chdir(t.TempDir())

	if out, code := run(t, []string{"make", "api"}, nil); code != 2 || !strings.Contains(out, "no OpenAPI document at openapi.json") {
		t.Errorf("without a document = %d %s", code, out)
	}

	if err := os.WriteFile("openapi.yaml", []byte("openapi: 3.1.0"), 0o600); err != nil {
		t.Fatal(err)
	}

	if out, code := run(t, []string{"make", "api", "openapi.yaml"}, nil); code != 2 || !strings.Contains(out, "is not an OpenAPI document in JSON") {
		t.Errorf("YAML = %d %s", code, out)
	}
}

func TestMakeAPINeedsTheVersionsOfTheProject(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)

	for file, content := range map[string]string{
		"openapi.json":  document,
		"routes/api.go": "package routes\n",
		"routes/v1.go":  "package routes\n",
	} {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if out, code := run(t, []string{"make", "api"}, nil); code != 1 || !strings.Contains(out, "routes/v1.go has no func V1") {
		t.Errorf("without V1 = %d %s", code, out)
	}

	if out, code := run(t, []string{"make", "api"}, nil); code != 1 || !strings.Contains(out, "routes/api.go has no app.Version(...) line") {
		t.Errorf("without app.Version = %d %s", code, out)
	}
}

// hostile is a document whose enums and bounds try to write code in the generated domain.
const hostile = `{"paths": {"/v1/widgets": {"post": {"requestBody": {"content": {"application/json": {"schema": {
	"required": ["kind", "label"], "properties": {
		"kind": {"type": "string", "enum": [["]string{func() string { return \"x\" }()}[0"]]},
		"label": {"type": "string", "enum": ["x` + "`" + `\n}\n//go:generate echo injected\ntype Z struct {\n\tY string ` + "`" + `"]},
		"name": {"type": "string", "maxLength": -1}, "code": {"type": "string", "minLength": 1e12}
	}}}}}}}}}`

func TestMakeAPIWritesNoCodeFromTheDocument(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)

	if err := os.WriteFile("openapi.json", []byte(hostile), 0o600); err != nil {
		t.Fatal(err)
	}

	if out, code := run(t, []string{"make", "api"}, nil); code != 0 {
		t.Fatalf("make:api = %d %s", code, out)
	}

	root, _ := os.OpenRoot("internal/widgets")

	for _, file := range []string{"params.go", "response.go", "widgets_test.go"} {
		content, err := root.ReadFile(file)
		text := string(content)

		if err != nil || strings.Contains(text, "func()") || strings.Contains(text, "go:generate") ||
			strings.Contains(text, "oneof") || len(content) > 10_000 {
			t.Errorf("%s holds code or a value of the document:\n%s", file, content)
		}
	}
}

func TestMakeAPILeavesTheIDToTheStore(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)

	if err := os.WriteFile("openapi.json", []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, code := run(t, []string{"make", "api"}, nil); code != 0 {
		t.Fatalf("make:api = %d", code)
	}

	// The document has an id property: the store gives the id, so the params never take it.
	if params, err := os.ReadFile("internal/products/params.go"); err != nil || strings.Contains(string(params), `json:"id`) {
		t.Errorf("params.go = %v:\n%s", err, params)
	}
}

func TestMakeAPIKeepsThePathOfTheDocument(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)

	doc := `{"paths": {"/v1/order_items": {"post": {"requestBody": {"content": {"application/json": {"schema": {
		"properties": {"qty": {"type": "integer"}}}}}}}}}}`

	if err := os.WriteFile("openapi.json", []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}

	if out, code := run(t, []string{"make", "api"}, nil); code != 0 {
		t.Fatalf("make:api = %d %s", code, out)
	}

	root, _ := os.OpenRoot(".")
	routes, _ := root.ReadFile("routes/order_items.go")

	if !strings.Contains(string(routes), `r.Get("/order_items/{id}", orderItem.Get).`) {
		t.Errorf("routes/order_items.go:\n%s", routes)
	}

	if !strings.Contains(string(routes), "Show an order item") {
		t.Errorf("routes/order_items.go has no summary with an:\n%s", routes)
	}
}
