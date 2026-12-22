package console

import (
	"bytes"
	"cmp"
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

// Nullable tells whether a field of the domain takes null, which UpdateParams writes with nullable.Value.
func (d domain) Nullable() bool {
	return slices.ContainsFunc(d.Fields, func(f field) bool { return f.Nullable })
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
		fmt.Sprintf("Added %s to version 1 in routes/v1.go: the routes are served under /v1/%s.", m.Routes, m.path),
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

	return madeResource{Files: files, Routes: d.Routes, path: d.Path, table: d.Table}, nil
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
	if !isModel(name, fields) {
		return domain{}, fmt.Errorf("give a model in PascalCase and its fields, not %q", name)
	}

	if versionName.MatchString(name) {
		return domain{}, fmt.Errorf("%s is the name of a version of the API, not of a model", name)
	}

	return namedDomain(name, fields), nil
}

// versionName is the name of the function of a version, V1, whose list of domains v1Routes a model V1 would take.
var versionName = regexp.MustCompile(`^V\d+$`)

// isModel tells whether the name is in PascalCase and the model has fields.
func isModel(name string, fields []field) bool {
	return modelName.MatchString(name) && len(fields) > 0
}

// namedDomain is the domain of the model name: Product gives the package products.
func namedDomain(name string, fields []field) domain {
	snake := strings.ToLower(camelBoundary.ReplaceAllString(name, "${1}_${2}"))
	singular := strings.ReplaceAll(snake, "_", " ")
	variable := strings.ToLower(name[:1]) + name[1:]

	return domain{
		Name: name, Package: strings.ReplaceAll(noun.Plural(snake), "_", ""), Table: noun.Plural(snake),
		Singular: singular, Plural: noun.Plural(singular), Path: strings.ReplaceAll(noun.Plural(snake), "_", "-"),
		Variable: unreserved(variable), File: snake, A: article(singular) + " " + singular,
		Routes: variable + "Routes", Fields: fields, Version: 1,
	}
}

// article is the indefinite article of the noun.
func article(noun string) string {
	if strings.ContainsAny(noun[:1], "aeio") {
		return "an"
	}

	return "a"
}

// unreserved is the variable, or record when the variable is a Go keyword, such as type.
func unreserved(variable string) string {
	if token.IsKeyword(variable) {
		return "record"
	}

	return variable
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

	return append(files, d.routesFile()), p.addRoutes(d)
}

// routesFile is the file of the routes of the domain: routes/products.go, named as its package, which never ends
// in a suffix such as _test or _linux that Go reads.
func (d domain) routesFile() string {
	return filepath.Join("routes", d.Package+".go")
}

// layers are the folders of a domain, always present: internal/products/interfaces...
var layers = []string{"interfaces", "application", "domain", "infrastructure"}

// writeDomain writes the façade of the domain in its folder of internal/, and its four layers in their folders. The
// folder and the file of its routes must not exist yet.
func (p project) writeDomain(d domain) ([]string, error) {
	dir := filepath.Join("internal", d.Package)

	if taken := p.taken(dir, d.routesFile()); taken != "" {
		return nil, fmt.Errorf("%s already exists", taken)
	}

	if err := p.makeLayers(dir); err != nil {
		return nil, err
	}

	targets := domainTargets(d, dir)

	return targetFiles(targets), p.renderAll(d, targets)
}

// makeLayers makes the folder of each layer in dir.
func (p project) makeLayers(dir string) error {
	errs := make([]error, len(layers))

	for i, layer := range layers {
		errs[i] = p.root.MkdirAll(filepath.Join(dir, layer), sourceFolder)
	}

	return cmp.Or(errs...)
}

// stubTarget is a stub and the file of the project it fills.
type stubTarget struct {
	stub string
	file string
}

// domainTargets are the files of the domain in dir: its façade, then its layers.
func domainTargets(d domain, dir string) []stubTarget {
	return []stubTarget{
		{"facade", filepath.Join(dir, d.Package+".go")},
		{"handler", filepath.Join(dir, "interfaces", "handler.go")},
		{"response", filepath.Join(dir, "interfaces", "response.go")},
		{"test", filepath.Join(dir, "interfaces", d.Package+"_test.go")},
		{"service", filepath.Join(dir, "application", "service.go")},
		{"params", filepath.Join(dir, "application", "params.go")},
		{"model", filepath.Join(dir, "domain", d.File+".go")},
		{"table", filepath.Join(dir, "infrastructure", "table.go")},
	}
}

// targetFiles are the files of the targets.
func targetFiles(targets []stubTarget) []string {
	files := make([]string, len(targets))

	for i, target := range targets {
		files[i] = target.file
	}

	return files
}

// renderAll writes each target until one fails.
func (p project) renderAll(d domain, targets []stubTarget) error {
	var err error

	for i := 0; i < len(targets) && err == nil; i++ {
		err = p.render(d, targets[i].stub, targets[i].file)
	}

	return err
}

// render writes the stub filled with the domain, formatted, at the path of the project.
func (p project) render(d domain, stub, file string) error {
	source, err := fill(d, stub)
	if err != nil {
		return err
	}

	return p.writeGo(file, source)
}

// fill is the stub filled with the domain.
func fill(d domain, stub string) ([]byte, error) {
	var source bytes.Buffer

	err := stubs.ExecuteTemplate(&source, stub+".go.tmpl", d)

	return source.Bytes(), err
}

// module is the path of the Go module of the project, read from its go.mod.
func (p project) module() (string, error) {
	content, err := p.root.ReadFile("go.mod")
	if err != nil {
		return "", err
	}

	return moduleOf(strings.Split(string(content), "\n"))
}

// moduleOf is the path that the module line of go.mod names.
func moduleOf(lines []string) (string, error) {
	index := slices.IndexFunc(lines, isModuleLine)
	if index < 0 {
		return "", errors.New("go.mod names no module")
	}

	return modulePath(lines[index]), nil
}

// isModuleLine tells whether the line of go.mod is its module line.
func isModuleLine(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "module ")
}

// modulePath is the path of the module line, without its comment and quotes.
func modulePath(line string) string {
	name := strings.TrimPrefix(strings.TrimSpace(line), "module ")
	name, _, _ = strings.Cut(name, "//")

	return strings.Trim(strings.TrimSpace(name), `"`)
}
