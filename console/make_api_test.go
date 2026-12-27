package console_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// schemas are the schemas that a document names.
const schemas = `{
		"Product": {"required": ["name", "status"], "properties": {
			"id": {"type": "integer"}, "name": {"type": "string", "minLength": 5, "maxLength": 80, "x-order": 1},
			"price": {"type": "number", "minimum": 2}, "stock": {"type": "integer", "maximum": 0},
			"status": {"type": "string", "enum": ["draft", "live"]}, "rank": {"type": "integer", "enum": [3, 4, null]},
			"site": {"type": ["string", "null"], "format": "uri"}, "active": {"type": "boolean"},
			"labels": {"type": "array", "items": {"type": "string", "description": "A label"}, "maxItems": 3},
			"seen_at": {"type": "string", "format": "date-time", "nullable": true},
				"code": {"$ref": "#/components/schemas/Code"},
			"note": {"type": "string", "description": "Any text"}
		}},
		"Code": {"anyOf": [{"type": "string", "format": "uuid"}, {"type": "null"}]},
		"Loop": {"$ref": "#/components/schemas/Loop"}
	}`

// document is an OpenAPI document with a POST of each path, whose JSON body is the schema.
func document(bodies map[string]string) string {
	paths := make([]string, 0, len(bodies))

	for path, schema := range bodies {
		paths = append(paths, fmt.Sprintf(
			`%q: {"post": {"requestBody": {"content": {"application/json": {"schema": %s}}}}}`, path, schema))
	}

	return fmt.Sprintf(`{"openapi": "3.1.0", "components": {"schemas": %s}, "paths": {%s}}`, schemas,
		strings.Join(paths, ","))
}

// withField is the schema of a body with one field, named label.
func withField(schema string) string {
	return `{"properties": {"label": ` + schema + `}}`
}

func TestMakeAPIWritesTheRulesOfADocument(t *testing.T) {
	inShop(t, one)
	file(t, "openapi.json", document(map[string]string{"/v1/products": `{"$ref": "#/components/schemas/Product"}`}))
	command("make api").passes(t, "Created: internal/products/routes.go\n", "Updated: bootstrap/domains_gen.go\n")
	holds(t, "internal/products/params.go", "import (\n\t\"time\"\n\n\t\"github.com/orbelhq/go-framework/v3/nullable\"\n)",
		"Name   string                    `json:\"name\" validate:\"required,min=5,max=80\"`",
		"Price  *float64                  `json:\"price,omitzero\" validate:\"min=2\"`",
		"Status string                    `json:\"status\" validate:\"required,oneof=draft live\"`",
		"Rank   nullable.Value[int]       `json:\"rank,omitzero\" validate:\"oneof=3 4\"`",
		"Site   nullable.Value[string]    `json:\"site,omitzero\" validate:\"url\"`",
		"SeenAt nullable.Value[time.Time] `json:\"seen_at,omitzero\"`",
		"Code   nullable.Value[string]    `json:\"code,omitzero\" validate:\"uuid\"`",
		"Labels []string                  `json:\"labels,omitzero\" validate:\"max=3\"`",
		"Active *bool                     `json:\"active,omitzero\"`")
	holds(t, "internal/products/product.go", "SeenAt *time.Time `json:\"seen_at\"`", "Labels []string   `json:\"labels\"`")
	holds(t, "database/migrations/0001_create_products.sql", `"name" VARCHAR(80) NOT NULL,`, `"site" TEXT,`,
		`"status" VARCHAR(255) NOT NULL`, `"note" TEXT,`, `"labels" JSON,`)
	holds(t, "tests/feature/products/products_test.go", `"name":"aaaaa"`, `"stock":0`, `"rank":3`, `"labels":["first"]`)
}

func TestARequiredTextOfADocumentIsNeverEmpty(t *testing.T) {
	inShop(t, one)
	file(t, "openapi.json", document(map[string]string{"/v1/tags": `{"required": ["label", "note"], "properties": {
		"label": {"type": "string", "minLength": 0}, "note": {"type": ["string", "null"]}, "hint": {"type": "string"}}}`}))
	command("make api").passes(t)
	holds(t, "internal/tags/params.go", "`json:\"label\" validate:\"required,min=1\"`",
		"`json:\"label,omitzero\" validate:\"min=1\"`", "`json:\"note,omitzero\"`", "`json:\"hint,omitzero\"`")
	holds(t, "tests/feature/tags/tags_test.go", "{\n\t\t`\"label\":\"\"`,\n\t}")
}

func TestMakeAPIRoutesEachDomainByItsVersion(t *testing.T) {
	inShop(t, one)
	file(t, "openapi.json", document(map[string]string{
		"/v1/tags": withField(`{"type": "string"}`), "/v2/product-lines": withField(`{"type": "string"}`),
		"/v1/tags/{id}": "{}", "/tags": "{}",
	}))
	command("make api openapi.json").passes(t, "\nUpdated: bootstrap/app.go\nUpdated: bootstrap/domains_gen.go\n")
	holds(t, "bootstrap/domains_gen.go", "{2: productlines.RoutesV2}", "{1: tags.Routes}")
	holds(t, "bootstrap/app.go", "{\n\tapp.Versions(2)\n\n\tapp.Seeds()\n}")
	command("make api --json").passes(t, `^{"files":[],"next":"",`+
		`"skipped":["internal/tags","internal/productlines"],"refused":[]}`+"\n$")
	command("make api").passes(t, "^Already there: internal/tags\nAlready there: internal/productlines\n$")
}

func TestMakeAPINamesThePathsItCannotServe(t *testing.T) {
	inShop(t, one)
	file(t, "openapi.json", document(map[string]string{
		"/v1/tags": withField(`{"type": "string"}`), "/v1/items": withField(`{"type": "string"}`),
		"/v1/sheep": withField(`{"type": "string"}`),
		"/v3/books": withField(`{"type": "string", "pattern": "^a"}`),
	}))
	command("make api").rejects(t, "Created: internal/tags/routes.go",
		`Not written: /v3/books: label: pattern "^a" is not supported`)
	command("make api --json").rejects(t, `"skipped":["internal/tags"]`, `"refused":[{"path":"/v1/items","reason":"`)
}

// refusedRules are schemas of a field that no code follows, and why.
var refusedRules = map[string]string{
	`{"type": "object"}`:                                            `type "object" is not supported`,
	`{"type": ["string", "integer"]}`:                               "the type [\"string\",\"integer\"] is not supported",
	`{}`:                                                            "the type null is not supported",
	`{"type": "string", "format": "ipv4"}`:                          `format "ipv4"`,
	`{"type": "string", "enum": ["a b"]}`:                           `enum ["a b"]`,
	`{"type": "integer", "enum": [1.5]}`:                            "enum [1.5]",
	`{"type": "boolean", "enum": [true]}`:                           "enum [true]",
	`{"type": "integer", "minLength": 2}`:                           "minLength 2",
	`{"type": "string", "maxLength": "2"}`:                          `maxLength "2"`,
	`{"type": "array", "items": {"type": "object"}}`:                "items",
	`{"type": "array", "items": {"type": "string", "enum": 1}}`:     "items",
	`{"type": "string", "minLength": 61}`:                           "no short example fits its rules",
	`{"type": "string", "maxLength": -1}`:                           "no short example",
	`{"type": "string", "format": "email", "maxLength": 5}`:         "no short example",
	`{"type": "number", "minimum": 1e30}`:                           "no short example",
	`{"type": "array", "items": {"type": "string"}, "minItems": 6}`: "no short example",
	`{"$ref": "#/components/schemas/Nope"}`:                         `schemas/Nope" leads nowhere`,
	`{"$ref": "#/components/schemas/Loop"}`:                         `leads to itself`,
}

func TestMakeAPIRefusesARuleThatNoCodeWouldFollow(t *testing.T) {
	inShop(t, one)

	for schema, want := range refusedRules {
		file(t, "openapi.json", document(map[string]string{"/v1/tags": withField(schema)}))
		command("make api").rejects(t, "Not written: /v1/tags: ", want)
	}
}

func TestMakeAPIRefusesABodyItCannotRead(t *testing.T) {
	inShop(t, one)

	for schema, want := range map[string]string{
		`{"properties": {"id": {"type": "integer"}}}`:  "give one field",
		`{"properties": {"item": {"type": "string"}}}`: `"item" is no name of a field`,
		`{"allOf": []}`:                         "allOf of its body is not supported",
		`null`:                                  "its POST has no JSON body",
		`{"$ref": "#/components/schemas/Loop"}`: "leads to itself",
		`{"properties": {"Name": {"type": "string"}}}`: `"Name" is no name of a field`,
	} {
		file(t, "openapi.json", document(map[string]string{"/v1/tags": schema}))
		command("make api").rejects(t, "Not written: /v1/tags: ", want)
	}
}

func TestMakeAPINeedsADocument(t *testing.T) {
	inShop(t, one)
	command("make api").fails(t, 2, "cannot read the OpenAPI document (JSON)", "Usage: orbel make api openapi.json")
	file(t, "openapi.yaml", "openapi: 3.1.0")
	command("make api openapi.yaml").fails(t, 2, "openapi.yaml is not an OpenAPI document in JSON")
	file(t, "openapi.json", "{}")
	command("make api").fails(t, 2, "it has no paths")
	file(t, "openapi.json", document(nil))
	command("make api").fails(t, 1, "openapi.json has no POST /v1/products")
}

func TestMakeAPIReportsADomainItCannotWrite(t *testing.T) {
	inShop(t, one)
	file(t, "openapi.json", document(map[string]string{"/v1/tags": withField(`{"type": "string"}`)}))
	file(t, "internal", "")
	command("make api").rejects(t, "Not written: /v1/tags: ", "internal")
}

func TestMakeAPIWritesNoCodeFromTheDocument(t *testing.T) {
	inShop(t, one)
	file(t, "openapi.json", document(map[string]string{
		"/v1/tags":  withField("{\"type\": \"string\", \"enum\": [\"x`\\n}\\n//go:generate echo injected\"]}"),
		"/v1/books": withField(`{"type": "string", "description": "*/ func init() {}", "default": "` + "`" + `"}`),
	}))
	command("make api").rejects(t, "Not written: /v1/tags: ")

	if _, err := os.Stat("internal/tags"); err == nil {
		t.Error("make api wrote the domain of an enum that is code")
	}

	if code := read(t, "internal/books/params.go"); strings.Contains(code, "init") {
		t.Errorf("params.go holds a text of the document:\n%s", code)
	}
}

func TestMakeAPIWritesNoDomainWhoseVersionItCannotOpen(t *testing.T) {
	inShop(t, "")
	file(t, "openapi.json", document(map[string]string{"/v3/tags": withField(`{"type": "string"}`)}))

	for body, want := range map[string]string{
		"\tapp.Versions(last)\n": "app.Versions(last) of bootstrap/app.go takes a number",
		"\tbroken(\n":            "bootstrap/app.go:",
	} {
		file(t, "bootstrap/app.go", appFile(body))
		command("make api").rejects(t, "Not written: /v3/tags: "+want)
	}

	file(t, "bootstrap/app.go", "package bootstrap\n")
	command("make api").rejects(t, "bootstrap/app.go has no func configure(app *orbel.App)")

	if _, err := os.Stat("internal"); err == nil {
		t.Error("make api wrote a domain that no version serves")
	}
}

func TestMakeAPIKeepsTheVersionsThatAreOpen(t *testing.T) {
	inShop(t, "\tapp.Versions(3)\n")
	file(t, "openapi.json", document(map[string]string{"/v2/tags": withField(`{"type": "string"}`)}))
	command("make api").passes(t)
	holds(t, "bootstrap/app.go", "\tapp.Versions(3)\n")
}

func TestTheTestOfAFieldWithOneValueExpectsNoChange(t *testing.T) {
	inShop(t, one)
	file(t, "openapi.json", document(map[string]string{"/v1/tags": withField(`{"type": "string", "enum": ["only"]}`)}))
	command("make api").passes(t)
	holds(t, "tests/feature/tags/tags_test.go", "res.Status != http.StatusNoContent")
}
