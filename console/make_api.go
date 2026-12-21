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

type document struct {
	Paths map[string]struct {
		Post *struct {
			RequestBody struct {
				Content map[string]struct {
					Schema schema `json:"schema"`
				} `json:"content"`
			} `json:"requestBody"`
		} `json:"post"`
	} `json:"paths"`
}

// runMakeAPI is design first: each POST /v1/products of an OpenAPI document with a JSON body becomes the domain
// internal/products and its routes in V1, with the rules of the body. An existing domain is left as it is.
func runMakeAPI(_ context.Context, c *cli) (result, error) {
	file := c.argument(0, "openapi.json")
	domains, err := c.project.readDomains(file)
	if err != nil {
		return nil, usage("%v. Usage: orbel make api openapi.json", err)
	}

	created, skipped, err := c.project.writeDomains(domains)
	if err != nil {
		return nil, err
	}

	return madeAPI{Created: created, Skipped: skipped}, nil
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
		post, match := doc.Paths[path].Post, resourcePath.FindStringSubmatch(path)

		if post == nil || match == nil {
			continue
		}

		body := post.RequestBody.Content["application/json"].Schema
		version, _ := strconv.Atoi(match[1])

		if d, err := newDomain(goName(noun.Singular(match[2])), schemaFields(body)); err == nil {
			d.Version, d.Path = version, match[2]
			domains = append(domains, d)
		}
	}

	return domains, nil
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
func (p project) writeDomains(domains []domain) (created, skipped []string, err error) {
	created, skipped = []string{}, []string{}

	for _, d := range domains {
		if _, err := p.root.Stat(filepath.Join("internal", d.Package)); err == nil {
			skipped = append(skipped, d.Package)

			continue
		}

		if _, err := p.create(d); err != nil {
			return created, skipped, err
		}

		created = append(created, d.Package)
	}

	return created, skipped, nil
}

func listOr(names []string, empty string) string {
	if len(names) == 0 {
		return empty
	}

	return strings.Join(names, ", ")
}

// addRoutes adds the call at the end of the function of the version in routes/v<N>.go, which it creates, with its
// line in routes/api.go, for a new version.
func (p project) addRoutes(version int, call string) error {
	file := fmt.Sprintf("routes/v%d.go", version)

	code, err := p.versionCode(file, version)
	if err != nil {
		return err
	}

	source, err := parseGo(file, code)
	if err != nil {
		return err
	}

	function := source.function(fmt.Sprintf("V%d", version))

	if function == nil {
		return fmt.Errorf("%s has no func V%d", file, version)
	}

	source.appendTo(function, call)

	return p.writeSource(file, source)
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

	return fmt.Appendf(nil, "package routes\n\nimport orbel \"github.com/orbelhq/go-framework\"\n\n"+
		"// V%[1]d is version %[1]d of the API: every route is served under /v%[1]d. One line per domain.\n"+
		"func V%[1]d(r *orbel.Router, app *orbel.App) {\n}\n", version), nil
}

// writeSource writes the code of the source, changed and formatted, at the path of the project.
func (p project) writeSource(file string, source *goSource) error {
	code, err := source.source()
	if err != nil {
		return err
	}

	return p.root.WriteFile(file, code, 0o600)
}

// writeGo writes the code, formatted, at the path of the project.
func (p project) writeGo(file string, code []byte) error {
	formatted, err := format.Source(code)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}

	return p.root.WriteFile(file, formatted, 0o600)
}
