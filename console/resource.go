package console

import (
	"bytes"
	"embed"
	"fmt"
	"path"
	"slices"
	"strings"
	"text/template"

	"github.com/orbelhq/go-framework/v3/database"
)

//go:embed templates/*.tmpl
var templateFiles embed.FS

// templates are those of a domain, named model.go.tmpl, handler.go.tmpl..., and that of a seed.
var templates = template.Must(template.ParseFS(templateFiles, "templates/*.tmpl"))

// resource is a resource to write: its names, its fields and the version that serves it.
type resource struct {
	names

	// Module is the Go module of the project.
	Module  string
	Version int
	Fields  []field
}

// change is the code that a file of the project takes.
type change struct {
	file string
	code []byte
}

// folder is the folder of the domain.
func (r resource) folder() string {
	return path.Join("internal", r.Package)
}

// Entry is the function that gives the routes of the domain: Routes, or RoutesV2 for a domain that starts in version 2.
func (r resource) Entry() string {
	if r.Version == 1 {
		return "Routes"
	}

	return fmt.Sprintf("RoutesV%d", r.Version)
}

// testFile is the test of the domain, in a package of its own.
func (r resource) testFile() string {
	return path.Join("tests", "feature", r.Package, r.Package+"_test.go")
}

// roles are the templates of a domain, a file per role; the model is in a file of its own name.
var roles = []string{"routes", "handler", "params", "response", "service"}

// files are the files of the domain, then its test.
func (r resource) files() ([]change, error) {
	paths := r.paths()
	files := make([]change, len(paths))

	for i, role := range slices.Concat(roles, []string{"model", "test"}) {
		files[i] = change{file: paths[i], code: render(role, r)}
	}

	return formatted(files)
}

// paths are the paths of the files of the domain, then of its test.
func (r resource) paths() []string {
	paths := make([]string, 0, len(roles)+2)

	for _, role := range roles {
		paths = append(paths, path.Join(r.folder(), role+".go"))
	}

	return append(paths, path.Join(r.folder(), r.File+".go"), r.testFile())
}

// render is the code of a template filled with a resource or a seed. The templates are those of this package, tried by
// its tests: they fill.
func render(name string, written any) []byte {
	var code bytes.Buffer

	_ = templates.ExecuteTemplate(&code, name+".go.tmpl", written)

	return code.Bytes()
}

// migration is the SQL that creates the table of the resource.
func (r resource) migration(dialect database.Dialect) string {
	columns := []string{"id " + dialect.IDType()}

	for _, field := range r.Fields {
		columns = append(columns, field.Column(dialect))
	}

	return fmt.Sprintf("CREATE TABLE %s (\n    %s\n);\n", dialect.Quote(r.Table), strings.Join(columns, ",\n    "))
}

// Uses tells whether a field of the params is written with the package, time or nullable.
func (r resource) Uses(name string) bool {
	return slices.ContainsFunc(r.Fields, func(f field) bool {
		return strings.Contains(f.Created()+f.Updated(), name+".")
	})
}

// Sample is the body of the test, a member of its JSON object per line.
func (r resource) Sample() string {
	members := make([]string, len(r.Fields))

	for i, field := range r.Fields {
		members[i] = field.member(field.Samples[0])
	}

	return strings.Join(members, ",` +\n\t`")
}

// Changed is the field that the test changes: the first one with two values, the first one of all when none has.
func (r resource) Changed() field {
	i := slices.IndexFunc(r.Fields, field.changes)

	return r.Fields[max(i, 0)]
}

// Filled are the fields that never hold an empty text: a change that gives one is refused.
func (r resource) Filled() []field {
	return slices.DeleteFunc(slices.Clone(r.Fields), func(f field) bool { return f.kind != "string" || f.isOptional() })
}

func (f field) changes() bool {
	return f.Samples[0] != f.Samples[1]
}

// member is the field with a value, in the JSON of an object.
func (f field) member(value string) string {
	return fmt.Sprintf("%q:%s", f.Name, value)
}

// Before and After are the field in the JSON of the test, before and after its change. Wrong is a value that it
// refuses, and Empty one that a required text does.
func (f field) Before() string { return f.member(f.Samples[0]) }
func (f field) After() string  { return f.member(f.Samples[1]) }
func (f field) Wrong() string  { return f.member("{}") }
func (f field) Empty() string  { return f.member(`""`) }

// Late is the answer to a write on the version that the client read, once the field changed: a field with one value
// only left the resource as it was.
func (f field) Late() string {
	if f.changes() {
		return "http.StatusPreconditionFailed"
	}

	return "http.StatusNoContent"
}
