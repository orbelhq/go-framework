package console

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/v3/database"
	"github.com/orbelhq/go-framework/v3/internal/domains"
)

// changed is the result of a command that changes the code of the project: the files that it wrote, and what to do
// next.
type changed struct {
	Files []string `json:"files"`
	Next  string   `json:"next"`
}

// text tells the files created from those of bootstrap/, which a command updates.
func (c changed) text() string {
	text := make([]string, 0, len(c.Files)+1)

	for _, file := range c.Files {
		if file == domains.File || file == appFile {
			text = append(text, "Updated: "+file)
		} else {
			text = append(text, "Created: "+file)
		}
	}

	if c.Next != "" {
		text = append(text, c.Next)
	}

	return strings.Join(append(text, ""), "\n")
}

// migrateNext is what to do once a domain is written.
const migrateNext = "Create its table: orbel migrate"

func runMakeResource(_ context.Context, c *cli) (result, error) {
	names, nameErr := namesOf(c.argument(""))
	fields, fieldsErr := parseFields(c.args[min(1, len(c.args)):])

	if err := cmp.Or(nameErr, fieldsErr); err != nil {
		return nil, usage("%v. Usage: orbel make resource Product name:string price:number", err)
	}

	created, updated, err := c.makeResource(resource{names: names, Fields: fields, Version: 1})
	if err != nil {
		return nil, err
	}

	return changed{Files: append(created, updated...), Next: migrateNext}, nil
}

// makeResource writes the domain of a resource, its test and the file of the domains, once the code of each is known,
// then its migration. It returns the files it created, and those of bootstrap/ that it updated.
func (c *cli) makeResource(wanted resource) (created, updated []string, err error) {
	files, err := c.project.plan(wanted)
	dialect, dialectErr := projectDialect()

	if err := cmp.Or(err, dialectErr); err != nil {
		return nil, nil, err
	}

	if err := c.project.write(files); err != nil {
		return nil, nil, err
	}

	migration, err := database.WriteMigration(migrations, "create_"+wanted.Table, wanted.migration(dialect))
	created = wanted.paths()

	for _, served := range files[len(created):] {
		updated = append(updated, served.file)
	}

	return append(created, migration), updated, err
}

// projectDialect is the dialect of the database of the project.
func projectDialect() (database.Dialect, error) {
	url, err := databaseURL()
	if err != nil {
		return nil, err
	}

	return database.DialectOf(url)
}

// plan is the code of the files of a resource that the project does not have, then of the ones of bootstrap/ that serve
// it.
func (p project) plan(wanted resource) ([]change, error) {
	if present := p.present(wanted.folder(), wanted.testFile()); present != "" {
		return nil, fmt.Errorf("%s exists already: nothing was written", present)
	}

	module, moduleErr := domains.ModulePath(p.root.FS())
	wanted.Module = module
	files, filesErr := wanted.files()
	opening, openErr := p.opening(wanted.Version)
	served, servedErr := p.generated(domains.Domain{
		Folder: wanted.Package, Package: wanted.Package, Entries: map[int]string{wanted.Version: wanted.Entry()},
	})

	return slices.Concat(files, opening, []change{served}), cmp.Or(moduleErr, filesErr, openErr, servedErr)
}

// opening is bootstrap/app.go once it opens the version, nothing when it does already.
func (p project) opening(version int) ([]change, error) {
	if version == 1 {
		return nil, nil
	}

	app, err := p.readApp()
	if err != nil {
		return nil, err
	}

	last, err := app.lastVersion()
	if err != nil || version <= last {
		return nil, err
	}

	openErr := app.openVersions(version)
	edited, err := app.change()

	return []change{edited}, cmp.Or(openErr, err)
}

// madeAPI is the result of orbel make api: what it changed, the domains that were there already, and the paths that no
// code can serve.
type madeAPI struct {
	changed

	Skipped []string  `json:"skipped"`
	Refused []refused `json:"refused"`
	// updated are the files of bootstrap/ that serve the new domains, each as often as it was written.
	updated []string
}

func (m madeAPI) text() string {
	var text []string

	for _, domain := range m.Skipped {
		text = append(text, "Already there: "+domain)
	}

	for _, path := range m.Refused {
		text = append(text, "Not written: "+path.Path+": "+path.Reason)
	}

	return m.changed.text() + strings.Join(append(text, ""), "\n")
}

// runMakeAPI is design first: each POST /v1/products of an OpenAPI document with a JSON body becomes a domain, with the
// rules of the body, routed by its version. A domain that exists already is left as it is, and a path that no code can
// serve is named with its reason: the command then exits with 1.
func runMakeAPI(_ context.Context, c *cli) (result, error) {
	file := c.argument("openapi.json")

	document, err := c.project.readDocument(file)
	if err != nil {
		return nil, usage("%v. Usage: orbel make api openapi.json", err)
	}

	resources, left := document.resources()
	made := madeAPI{changed: changed{Files: []string{}}, Skipped: []string{}, Refused: left}

	for _, wanted := range resources {
		c.makeOne(&made, wanted)
	}

	return made.outcome(file)
}

// makeOne writes a resource, unless its domain is there already.
func (c *cli) makeOne(made *madeAPI, wanted resource) {
	if c.project.exists(wanted.folder()) {
		made.Skipped = append(made.Skipped, wanted.folder())

		return
	}

	created, updated, err := c.makeResource(wanted)
	if err != nil {
		path := fmt.Sprintf("/v%d/%s", wanted.Version, wanted.Path)
		made.Refused = append(made.Refused, refused{Path: path, Reason: err.Error()})

		return
	}

	made.Files = append(made.Files, created...)
	made.updated = append(made.updated, updated...)
}

// outcome is the result of orbel make api, which fails when a path was refused, or when the document has none.
func (m madeAPI) outcome(file string) (result, error) {
	if len(m.Files)+len(m.Skipped)+len(m.Refused) == 0 {
		return nil, fmt.Errorf("%s has no POST /v1/products: a resource is made from the body of such a path", file)
	}

	if len(m.Files) > 0 {
		slices.Sort(m.updated)
		m.Files, m.Next = append(m.Files, slices.Compact(m.updated)...), migrateNext
	}

	if len(m.Refused) > 0 {
		return m, exitCode(1)
	}

	m.Refused = []refused{}

	return m, nil
}
