package console

import (
	"bytes"
	"embed"
	"fmt"
	"go/format"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"
)

//go:embed stubs/*.tmpl
var stubs embed.FS

var (
	modelName  = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)
	fieldName  = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	wordStart  = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	initialism = map[string]string{"id": "ID", "url": "URL", "api": "API", "uuid": "UUID", "http": "HTTP", "ip": "IP"}
	fieldTypes = map[string][3]string{
		"string": {"string", "string", `"Ada"`}, "int": {"int", "integer", "1"},
		"float": {"float64", "numeric", "1.5"}, "bool": {"bool", "boolean", "true"},
	}
)

// domain is what the stubs of make:resource fill: Product gives the package products, the table products and the
// path /products.
type domain struct {
	Name, Package, Singular, Plural, Table, Path, Variable, File, A, Routes, Module string
	Fields                                                                          []field
}

type field struct {
	Go, Type, JSON, Rule, Example string
}

func runMakeResource(c *Console) int {
	usage := "Usage: orbel make:resource Product name:string price:float (types: string, int, float, bool)"

	d, err := newDomain(append(c.args[1:], "", "")[0], c.args[min(2, len(c.args)):])

	if err != nil {
		c.line("%v. %s", err, usage)

		return 2
	}

	files, err := d.write()

	if err != nil {
		c.line("%v", err)

		return 1
	}

	call := d.Routes + "(r, app)"

	if c.json {
		return c.print(map[string]any{"files": files, "routes": call})
	}

	c.line("Created: %s", strings.Join(files, ", "))
	c.line("Add %s to V1 in routes/v1.go to serve them under /v1/%s.", call, d.Path)
	c.line("With STORAGE_DRIVER=database, create the table: orbel make:migration create_%s.", d.Table)

	return 0
}

func newDomain(name string, definitions []string) (domain, error) {
	if !modelName.MatchString(name) || len(definitions) == 0 {
		return domain{}, fmt.Errorf("give a model in PascalCase and its fields, not %q", name)
	}

	snake := strings.ToLower(wordStart.ReplaceAllString(name, "${1}_${2}"))
	d := domain{
		Name: name, Package: strings.ReplaceAll(snake, "_", "") + "s", Table: snake + "s",
		Singular: strings.ReplaceAll(snake, "_", " "), Path: strings.ReplaceAll(snake, "_", "-") + "s",
		Variable: strings.ToLower(name[:1]) + name[1:],
	}
	d.Plural, d.File, d.A, d.Module = d.Singular+"s", snake, "a "+d.Singular, module()
	d.Routes = d.Variable + "Routes"

	if strings.ContainsAny(snake[:1], "aeiou") {
		d.A = "an " + d.Singular
	}

	if token.IsKeyword(d.Variable) {
		d.Variable = "item"
	}

	fields, err := parseFields(definitions)
	d.Fields = fields

	return d, err
}

// parseFields reads name:string price:float.
func parseFields(definitions []string) ([]field, error) {
	var fields []field

	for _, definition := range definitions {
		json, kind, _ := strings.Cut(definition, ":")
		types, ok := fieldTypes[kind]

		if !ok || !fieldName.MatchString(json) || json == "id" {
			return nil, fmt.Errorf("%q is not a field such as name:string", definition)
		}

		fields = append(fields, field{Go: goName(json), Type: types[0], JSON: json, Rule: types[1], Example: types[2]})
	}

	return fields, nil
}

// goName turns user_id into UserID.
func goName(snake string) string {
	var name strings.Builder

	for _, word := range strings.Split(snake, "_") {
		if upper, ok := initialism[word]; ok {
			name.WriteString(upper)
		} else if word != "" {
			name.WriteString(strings.ToUpper(word[:1]) + word[1:])
		}
	}

	return name.String()
}

// write writes the model, the resource, the handler and the test of the domain in internal/, and its routes in
// routes/. The package must not exist yet.
func (d domain) write() ([]string, error) {
	dir := filepath.Join("internal", d.Package)

	if _, err := os.Stat(dir); err == nil {
		return nil, fmt.Errorf("%s already exists", dir)
	}

	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}

	files := []string{}

	for _, stub := range [][2]string{
		{"model", filepath.Join(dir, d.File+".go")}, {"resource", filepath.Join(dir, "resource.go")},
		{"handler", filepath.Join(dir, "handler.go")}, {"test", filepath.Join(dir, d.Package+"_test.go")},
		{"routes", filepath.Join("routes", d.Table+".go")},
	} {
		path := stub[1]

		if err := d.render(stub[0], path); err != nil {
			return files, err
		}

		files = append(files, path)
	}

	return files, nil
}

func (d domain) render(stub, path string) error {
	parsed, err := template.ParseFS(stubs, "stubs/"+stub+".go.tmpl")

	if err != nil {
		return err
	}

	var source bytes.Buffer

	if err := parsed.Execute(&source, d); err != nil {
		return err
	}

	formatted, err := format.Source(source.Bytes())

	if err != nil {
		return err
	}

	return os.WriteFile(path, formatted, 0o600)
}

// module is the module of the project, read from go.mod: app for a project made by orbel new.
func module() string {
	content, _ := os.ReadFile("go.mod")

	for _, line := range strings.Split(string(content), "\n") {
		if name, ok := strings.CutPrefix(line, "module "); ok {
			return strings.TrimSpace(name)
		}
	}

	return "app"
}
