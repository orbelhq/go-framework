package console

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/orbelhq/go-framework/internal/noun"
)

// resourcePath is a collection of an OpenAPI document that make api turns into a domain: /v1/products.
var resourcePath = regexp.MustCompile(`^/v(\d+)/([a-z][a-z0-9_]*s)$`)

// schema is the part of an OpenAPI schema that make api reads.
type schema struct {
	Type       any               `json:"type"`
	Format     string            `json:"format"`
	Required   []string          `json:"required"`
	Properties map[string]schema `json:"properties"`
	Enum       []any             `json:"enum"`
	MinLength  *float64          `json:"minLength"`
	MaxLength  *float64          `json:"maxLength"`
	Minimum    *float64          `json:"minimum"`
	Maximum    *float64          `json:"maximum"`
	MinEntries *float64          `json:"minItems"`
	MaxEntries *float64          `json:"maxItems"`
}

// document is the part of an OpenAPI document that make api reads: the POST of each path.
type document struct {
	Paths map[string]struct {
		Post *operation `json:"post"`
	} `json:"paths"`
}

// operation is the part of an operation that make api reads: the schema of its JSON body.
type operation struct {
	RequestBody struct {
		Content map[string]struct {
			Schema schema `json:"schema"`
		} `json:"content"`
	} `json:"requestBody"`
}

// runMakeAPI is design first: each POST /v1/products of an OpenAPI document with a JSON body becomes the domain
// internal/products and its routes in V1, with the rules of the body. An existing domain is left as it is.
func runMakeAPI(_ context.Context, c *cli) (result, error) {
	file := c.argument(0, "openapi.json")
	domains, err := c.project.readDomains(file)
	if err != nil {
		return nil, usage("%v. Usage: orbel make api openapi.json", err)
	}

	made, err := c.project.writeDomains(domains)
	if err != nil {
		return nil, err
	}

	return made, nil
}

// madeAPI is the result of orbel make api: the domains it created and those already there.
type madeAPI struct {
	Created []string `json:"created"`
	Skipped []string `json:"skipped"`
}

func (m madeAPI) text() string {
	text := lines("Created: " + listOr(m.Created, "nothing"))

	if len(m.Skipped) > 0 {
		text += lines("Already there: " + strings.Join(m.Skipped, ", "))
	}

	return text
}

// readDomains reads the domains of the OpenAPI document, in the order of their paths.
func (p project) readDomains(file string) ([]domain, error) {
	doc, err := p.readDocument(file)
	if err != nil {
		return nil, err
	}

	var domains []domain

	for _, path := range slices.Sorted(maps.Keys(doc.Paths)) {
		domains = append(domains, domainsAt(path, doc.Paths[path].Post)...)
	}

	return domains, nil
}

// domainsAt is the domain of a collection path such as /v1/products with a POST, none for the other paths.
func domainsAt(path string, post *operation) []domain {
	match := resourcePath.FindStringSubmatch(path)
	if post == nil || match == nil {
		return nil
	}

	return post.domains(match)
}

// domains is the domain of the operation at the path that match holds, none when its body gives no field.
func (o operation) domains(match []string) []domain {
	d, err := newDomain(goName(noun.Singular(match[2])), schemaFields(o.RequestBody.Content["application/json"].Schema))
	if err != nil {
		return nil
	}

	d.Version, _ = strconv.Atoi(match[1])
	d.Path = match[2]

	return []domain{d}
}

func (p project) readDocument(file string) (document, error) {
	var doc document

	content, err := p.root.ReadFile(file)
	if err != nil {
		return doc, fmt.Errorf("cannot read the OpenAPI document (JSON): %w", err)
	}

	if err := json.Unmarshal(content, &doc); err != nil {
		return doc, fmt.Errorf("%s is not an OpenAPI document in JSON: %w", file, err)
	}

	return doc, nil
}

// writeDomains writes each domain that is not in internal/ yet.
func (p project) writeDomains(domains []domain) (madeAPI, error) {
	made := madeAPI{Created: []string{}, Skipped: []string{}}

	var err error

	for i := 0; i < len(domains) && err == nil; i++ {
		err = p.addDomain(&made, domains[i])
	}

	return made, err
}

// addDomain writes the domain, or skips it when its package exists.
func (p project) addDomain(made *madeAPI, d domain) error {
	if p.exists(filepath.Join("internal", d.Package)) {
		made.Skipped = append(made.Skipped, d.Package)

		return nil
	}

	if _, err := p.create(d); err != nil {
		return err
	}

	made.Created = append(made.Created, d.Package)

	return nil
}

// exists tells whether the file or folder is in the project.
func (p project) exists(file string) bool {
	_, err := p.root.Stat(file)

	return err == nil
}

func listOr(names []string, empty string) string {
	if len(names) == 0 {
		return empty
	}

	return strings.Join(names, ", ")
}

// addRoutes writes the function of the routes of the domain in its own file of routes/, and adds it to its version in
// routes/v<N>.go. A new version is created, with its line in routes/api.go.
func (p project) addRoutes(d domain) error {
	file := fmt.Sprintf("routes/v%d.go", d.Version)

	source, err := p.versionSource(file, d.Version)
	if err != nil {
		return err
	}

	code, err := registeredCode(source, d)
	if err != nil {
		return err
	}

	return p.writeRoutes(d, file, code)
}

// writeRoutes writes the file of the routes of the domain, then the code of the version that lists them.
func (p project) writeRoutes(d domain, file string, code []byte) error {
	err := p.render(d, "routes", d.routesFile())
	if err == nil {
		err = p.root.WriteFile(file, code, sourceFile)
	}

	return err
}

// registeredCode is the code of the version with the routes of the domain added, made before any file is written.
func registeredCode(source *goSource, d domain) ([]byte, error) {
	if err := source.register(d); err != nil {
		return nil, err
	}

	return source.source()
}

// register adds the routes of the domain to its version: a line at the end of the list v<N>Routes, or, in a file
// written before the list, a call at the end of the function V<N>.
func (s *goSource) register(d domain) error {
	if list := s.list(domainList(d.Version)); list != nil {
		s.appendElement(list, d.Routes)

		return nil
	}

	return s.appendToFunction(fmt.Sprintf("V%d", d.Version), d.Routes+"(r, app)")
}

// domainList is the name of the list of the routes of the domains of the version: v1Routes.
func domainList(version int) string {
	return fmt.Sprintf("v%dRoutes", version)
}

// versionSource is the parsed code of the routes of the version.
func (p project) versionSource(file string, version int) (*goSource, error) {
	code, err := p.versionCode(file, version)
	if err != nil {
		return nil, err
	}

	return parseGo(file, code)
}

// versionCode is the code of the routes of the version, new when the file does not exist yet.
func (p project) versionCode(file string, version int) ([]byte, error) {
	code, err := p.root.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return p.newVersion(version)
	}

	return code, err
}

// newVersion is the code of a new version, which it registers in routes/api.go after the last version.
func (p project) newVersion(version int) ([]byte, error) {
	if err := p.registerVersion(version); err != nil {
		return nil, err
	}

	var code bytes.Buffer

	err := stubs.ExecuteTemplate(&code, "version.go.tmpl", version)

	return code.Bytes(), err
}

// writeSource writes the code of the source, changed and formatted, at the path of the project.
func (p project) writeSource(file string, source *goSource) error {
	code, err := source.source()
	if err != nil {
		return err
	}

	return p.root.WriteFile(file, code, sourceFile)
}

// writeGo writes the code, formatted, at the path of the project.
func (p project) writeGo(file string, code []byte) error {
	formatted, err := format.Source(code)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}

	return p.root.WriteFile(file, formatted, sourceFile)
}
