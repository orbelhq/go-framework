package console

import (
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
// internal/products and a function of routes in routes/v1.go, which V1 runs, with the rules of the body. An existing
// domain is left as it is; nothing is written when a new domain cannot be.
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

	err := p.refusal(domains)

	for i := 0; i < len(domains) && err == nil; i++ {
		err = p.addDomain(&made, domains[i])
	}

	return made, err
}

// refusal is the first reason not to write a domain that is not in internal/ yet, found before any is written.
func (p project) refusal(domains []domain) error {
	var err error

	for i := 0; i < len(domains) && err == nil; i++ {
		err = p.domainRefusal(domains[i])
	}

	return err
}

// domainRefusal is the reason not to write the domain, or nil when it can be written or exists already.
func (p project) domainRefusal(d domain) error {
	if p.exists(filepath.Join("internal", d.Package)) {
		return nil
	}

	_, err := p.versionWithDomain(d)

	return err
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

// exists tells whether the file, folder or link is in the project.
func (p project) exists(file string) bool {
	_, err := p.root.Lstat(file)

	return err == nil
}

func listOr(names []string, empty string) string {
	if len(names) == 0 {
		return empty
	}

	return strings.Join(names, ", ")
}

// versionSource is the parsed code of the routes of the version, new when the file does not exist yet, and the
// change to routes/api.go that registers a new version.
func (p project) versionSource(file string, version int) (*goSource, []change, error) {
	code, registered, err := p.versionCode(file, version)
	if err != nil {
		return nil, nil, err
	}

	source, err := parseGo(file, code)

	return source, registered, err
}

// versionCode is the code of the routes of the version, new when the file does not exist yet, and the change to
// routes/api.go that registers a new version.
func (p project) versionCode(file string, version int) ([]byte, []change, error) {
	code, err := p.root.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return p.newVersion(version)
	}

	return code, nil, err
}

// newVersion is the code of a new version, and the change to routes/api.go that registers it after the last version.
func (p project) newVersion(version int) ([]byte, []change, error) {
	api, err := p.registeredVersion(version)
	if err != nil {
		return nil, nil, err
	}

	code, err := fill(domain{Version: version}, "version")

	return code, []change{{apiFile, api}}, err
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
