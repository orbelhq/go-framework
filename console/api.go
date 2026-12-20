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
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/orbelhq/go-framework/internal/noun"
)

// resourcePath is a collection of an OpenAPI document that make:api turns into a domain: /v1/products.
var resourcePath = regexp.MustCompile(`^/v(\d+)/([a-z][a-z0-9_]*s)$`)

// schema is the part of an OpenAPI schema that make:api reads.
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
	MinItems   *float64          `json:"minItems"`
	MaxItems   *float64          `json:"maxItems"`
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
func runMakeAPI(_ context.Context, c *Console) int {
	file := c.argument(1, "openapi.json")
	domains, err := readDomains(file)

	if err != nil {
		c.line("%v. Usage: orbel make:api openapi.json", err)

		return 2
	}

	created, skipped, err := writeDomains(domains)

	if err != nil {
		c.line("%v", err)

		return 1
	}

	if c.json {
		return c.print(map[string]any{"created": created, "skipped": skipped})
	}

	c.line("Created: %s", listOr(created, "nothing"))

	if len(skipped) > 0 {
		c.line("Already there: %s", strings.Join(skipped, ", "))
	}

	return 0
}

// readDomains reads the domains of the OpenAPI document, in the order of their paths.
func readDomains(file string) ([]domain, error) {
	doc, err := readDocument(file)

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

func readDocument(file string) (document, error) {
	var doc document

	content, err := os.ReadFile(filepath.Clean(file))

	if err != nil {
		return doc, fmt.Errorf("no OpenAPI document at %s (JSON)", file)
	}

	if err := json.Unmarshal(content, &doc); err != nil {
		return doc, fmt.Errorf("%s is not an OpenAPI document in JSON: %w", file, err)
	}

	return doc, nil
}

// writeDomains writes each domain that is not in internal/ yet.
func writeDomains(domains []domain) (created, skipped []string, err error) {
	created, skipped = []string{}, []string{}

	for _, d := range domains {
		if _, err := os.Stat(filepath.Join("internal", d.Package)); err == nil {
			skipped = append(skipped, d.Package)

			continue
		}

		if _, err := d.create(); err != nil {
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

// addRoutes adds the call to the function of the version in routes/v<N>.go, which it creates, with its line in
// routes/api.go, for a new version.
func addRoutes(version int, call string) error {
	path := fmt.Sprintf("routes/v%d.go", version)
	code, err := os.ReadFile(filepath.Clean(path))

	if errors.Is(err, fs.ErrNotExist) {
		code, err = newVersion(version)
	}

	if err != nil {
		return err
	}

	head := fmt.Sprintf("func V%d(r *orbel.Router, app *orbel.App) {\n", version)
	start := bytes.Index(code, []byte(head))

	if start < 0 {
		return fmt.Errorf("%s has no func V%d", path, version)
	}

	body := start + len(head) - 1
	end := body + bytes.Index(code[body:], []byte("\n}\n")) + 1
	code = slices.Concat(code[:end], []byte("\t"+call+"\n"), code[end:])

	return writeGo(path, code)
}

// newVersion is the code of a new version, which it registers in routes/api.go after the last version.
func newVersion(version int) ([]byte, error) {
	api, err := os.ReadFile("routes/api.go")

	if err != nil {
		return nil, err
	}

	last := bytes.LastIndex(api, []byte("app.Version("))

	if last < 0 {
		return nil, errors.New("routes/api.go has no app.Version(...) line")
	}

	end := last + bytes.IndexByte(api[last:], '\n') + 1
	line := fmt.Sprintf("\tapp.Version(%d, V%d)\n", version, version)

	if err := writeGo("routes/api.go", slices.Concat(api[:end], []byte(line), api[end:])); err != nil {
		return nil, err
	}

	return fmt.Appendf(nil, "package routes\n\nimport orbel \"github.com/orbelhq/go-framework\"\n\n"+
		"// V%[1]d is version %[1]d of the API: every route is served under /v%[1]d. One line per domain.\n"+
		"func V%[1]d(r *orbel.Router, app *orbel.App) {\n}\n", version), nil
}

func writeGo(path string, code []byte) error {
	formatted, err := format.Source(code)

	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	root, err := os.OpenRoot(".")

	if err != nil {
		return err
	}

	defer func() { _ = root.Close() }()

	return root.WriteFile(path, formatted, 0o600)
}
