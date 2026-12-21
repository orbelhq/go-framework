package console

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/template"

	"github.com/orbelhq/go-framework/internal/noun"
)

//go:embed stubs/*.tmpl
var stubFiles embed.FS

// stubs are the templates of make resource, named model.go.tmpl, handler.go.tmpl...
var stubs = template.Must(template.ParseFS(stubFiles, "stubs/*.tmpl"))

var (
	modelName     = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)
	camelBoundary = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	initialism    = map[string]string{"id": "ID", "url": "URL", "api": "API", "uuid": "UUID", "http": "HTTP", "ip": "IP"}
	// fieldTypes gives the Go type of each type of make resource, and an example value.
	fieldTypes = map[string][2]string{
		"string": {"string", `"Ada"`}, "int": {"int", "1"}, "float": {"float64", "1.5"}, "bool": {"bool", "true"},
		"array": {"[]string", `[]string{"Ada"}`},
	}
)

// domain is what the stubs of make resource fill: Product gives the package products, the table products and the
// path /products.
type domain struct {
	Name, Package, Singular, Plural, Table, Path, Variable, File, A, Routes, Module string
	Fields                                                                          []field
	Version                                                                         int
}

// field is one field of the model: Tag holds its validate tag without required, which Required adds on creation.
type field struct {
	Go, Type, JSON, Tag, Example string
	Required, Nullable           bool
}

// CreateType is the type of the field in CreateParams: a pointer when null is allowed.
func (f field) CreateType() string {
	if f.Nullable {
		return "*" + f.Type
	}

	return f.Type
}

// UpdateType is the type of the field in UpdateParams, where every field is optional: a pointer, or a slice, or a
// nullable.Value when null clears it.
func (f field) UpdateType() string {
	if f.Nullable {
		return "nullable.Value[" + f.Type + "]"
	}

	if strings.HasPrefix(f.Type, "[]") {
		return f.Type
	}

	return "*" + f.Type
}

// Omit is the json option that leaves a field out of UpdateParams when the client does not send it.
func (f field) Omit() string {
	if f.Nullable {
		return "omitzero"
	}

	return "omitempty"
}

// Nullable tells whether a field of the domain takes null, which UpdateParams writes with nullable.Value.
func (d domain) Nullable() bool {
	return slices.ContainsFunc(d.Fields, func(f field) bool { return f.Nullable })
}

// CreateTag is the validate tag of the field in CreateParams.
func (f field) CreateTag() string {
	if f.Required {
		return strings.Trim("required,"+f.Tag, ",")
	}

	return f.Tag
}

// madeResource is the result of orbel make resource.
type madeResource struct {
	Files  []string `json:"files"`
	Routes string   `json:"routes"`
	path   string
	table  string
}

func (m madeResource) text() string {
	return lines(
		"Created: "+strings.Join(m.Files, ", "),
		fmt.Sprintf("Added %s to V1 in routes/v1.go: the routes are served under /v1/%s.", m.Routes, m.path),
		fmt.Sprintf("With STORAGE_DRIVER=database, create the table: orbel make migration create_%s.", m.table),
	)
}

func runMakeResource(_ context.Context, c *cli) (result, error) {
	d, err := domainOf(c.args)
	if err != nil {
		return nil, usage("%v. Usage: orbel make resource Product name:string price:float "+
			"(types: string, int, float, bool, array)", err)
	}

	files, err := c.project.create(d)
	if err != nil {
		return nil, err
	}

	return madeResource{Files: files, Routes: d.Routes + "(r, app)", path: d.Path, table: d.Table}, nil
}

// domainOf reads make resource Product name:string price:float.
func domainOf(args []string) (domain, error) {
	fields, err := parseFields(args[min(1, len(args)):])
	if err != nil {
		return domain{}, err
	}

	name := ""

	if len(args) > 0 {
		name = args[0]
	}

	return newDomain(name, fields)
}

func newDomain(name string, fields []field) (domain, error) {
	if !modelName.MatchString(name) || len(fields) == 0 {
		return domain{}, fmt.Errorf("give a model in PascalCase and its fields, not %q", name)
	}

	snake := strings.ToLower(camelBoundary.ReplaceAllString(name, "${1}_${2}"))
	d := domain{
		Name: name, Package: strings.ReplaceAll(noun.Plural(snake), "_", ""), Table: noun.Plural(snake),
		Singular: strings.ReplaceAll(snake, "_", " "), Path: strings.ReplaceAll(noun.Plural(snake), "_", "-"),
		Variable: strings.ToLower(name[:1]) + name[1:], Fields: fields, Version: 1,
	}
	d.Plural, d.File, d.A = noun.Plural(d.Singular), snake, "a "+d.Singular
	d.Routes = d.Variable + "Routes"

	if strings.ContainsAny(snake[:1], "aeio") {
		d.A = "an " + d.Singular
	}

	if token.IsKeyword(d.Variable) {
		d.Variable = "item"
	}

	return d, nil
}

// parseFields reads name:string price:float.
func parseFields(definitions []string) ([]field, error) {
	var fields []field

	for _, definition := range definitions {
		json, kind, _ := strings.Cut(definition, ":")
		types, ok := fieldTypes[kind]

		if !ok || !noun.IsSnake(json) || json == "id" {
			return nil, fmt.Errorf("%q is not a field such as name:string", definition)
		}

		fields = append(fields, field{
			Go: goName(json), Type: types[0], JSON: json, Example: types[1], Required: true,
		})
	}

	return fields, nil
}

// goName turns user_id into UserID.
func goName(snake string) string {
	var name strings.Builder

	for word := range strings.SplitSeq(snake, "_") {
		if upper, ok := initialism[word]; ok {
			name.WriteString(upper)
		} else if word != "" {
			name.WriteString(strings.ToUpper(word[:1]) + word[1:])
		}
	}

	return name.String()
}

// create writes the domain in the Go module of the project and adds its routes to its version.
func (p project) create(d domain) ([]string, error) {
	module, err := p.module()
	if err != nil {
		return nil, err
	}

	d.Module = module
	files, err := p.writeDomain(d)
	if err != nil {
		return files, err
	}

	return files, p.addRoutes(d.Version, d.Routes+"(r, app)")
}

// writeDomain writes the model, its params, its response, the handler and the test of the domain in internal/, and its
// routes in routes/. The package must not exist yet.
func (p project) writeDomain(d domain) ([]string, error) {
	dir := filepath.Join("internal", d.Package)

	if _, err := p.root.Stat(dir); err == nil {
		return nil, fmt.Errorf("%s already exists", dir)
	}

	if err := p.root.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}

	files := []string{}

	for _, stub := range [][2]string{
		{"model", filepath.Join(dir, d.File+".go")}, {"params", filepath.Join(dir, "params.go")},
		{"response", filepath.Join(dir, "response.go")}, {"handler", filepath.Join(dir, "handler.go")},
		{"test", filepath.Join(dir, d.Package+"_test.go")},
		{"routes", filepath.Join("routes", d.Table+".go")},
	} {
		path := stub[1]

		if err := p.render(d, stub[0], path); err != nil {
			return files, err
		}

		files = append(files, path)
	}

	return files, nil
}

// render writes the stub filled with the domain, formatted, at the path of the project.
func (p project) render(d domain, stub, file string) error {
	var source bytes.Buffer

	if err := stubs.ExecuteTemplate(&source, stub+".go.tmpl", d); err != nil {
		return err
	}

	return p.writeGo(file, source.Bytes())
}

// module is the path of the Go module of the project, read from its go.mod.
func (p project) module() (string, error) {
	content, err := p.root.ReadFile("go.mod")
	if err != nil {
		return "", err
	}

	for line := range strings.SplitSeq(string(content), "\n") {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			name, _, _ = strings.Cut(name, "//")

			return strings.Trim(strings.TrimSpace(name), `"`), nil
		}
	}

	return "", errors.New("go.mod names no module")
}
