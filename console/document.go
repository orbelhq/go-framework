package console

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// apiDocument is an OpenAPI document in JSON, which make api reads: one resource for each POST /v1/products.
type apiDocument map[string]any

// resourcePath is the path of a collection: /v1/product-lines.
var resourcePath = regexp.MustCompile(`^/v([1-9][0-9]{0,3})/([a-z][a-z0-9]*(?:-[a-z0-9]+)*)$`)

// bodyKeywords are the keywords of a JSON body that its code follows, or that only describe it.
var bodyKeywords = []string{
	"type", "properties", "required", "additionalProperties", "title", "description", "example", "examples",
}

// refused is a path of the document that makes no resource, and why.
type refused struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// readDocument reads the OpenAPI document of a file of the project.
func (p project) readDocument(file string) (apiDocument, error) {
	content, err := p.root.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("cannot read the OpenAPI document (JSON): %w", err)
	}

	var document apiDocument
	if err := json.Unmarshal(content, &document); err != nil {
		return nil, fmt.Errorf("%s is not an OpenAPI document in JSON: %w", file, err)
	}

	if member(document["paths"]) == nil {
		return nil, fmt.Errorf("%s is not an OpenAPI document: it has no paths", file)
	}

	return document, nil
}

// resources are the resources of the document, in the order of their paths, and the paths that make none.
func (d apiDocument) resources() ([]resource, []refused) {
	var (
		made []resource
		left []refused
	)

	for _, path := range d.collections() {
		resource, err := d.resourceAt(path)
		if err != nil {
			left = append(left, refused{Path: path, Reason: err.Error()})

			continue
		}

		made = append(made, resource)
	}

	return made, left
}

// collections are the paths such as /v1/products with a POST.
func (d apiDocument) collections() []string {
	paths := member(d["paths"])

	return slices.DeleteFunc(slices.Sorted(maps.Keys(paths)), func(path string) bool {
		return !resourcePath.MatchString(path) || member(paths[path])["post"] == nil
	})
}

// resourceAt is the resource that the POST of a path creates.
func (d apiDocument) resourceAt(path string) (resource, error) {
	match := resourcePath.FindStringSubmatch(path)
	version, _ := strconv.Atoi(match[1])

	names, err := namesAt(match[2])
	if err != nil {
		return resource{}, err
	}

	body, err := d.bodyOf(path)
	if err != nil {
		return resource{}, err
	}

	fields, err := d.fieldsOf(body)

	return resource{names: names, Version: version, Fields: fields}, err
}

// bodyOf is the schema of the JSON body of the POST of a path.
func (d apiDocument) bodyOf(path string) (map[string]any, error) {
	schema, err := d.at(member(d["paths"])[path], "post", "requestBody", "content", "application/json", "schema")
	if err != nil {
		return nil, err
	}

	body := member(schema)
	if body == nil {
		return nil, errors.New("its POST has no JSON body")
	}

	unknown := slices.DeleteFunc(slices.Sorted(maps.Keys(body)), func(keyword string) bool {
		return slices.Contains(bodyKeywords, keyword) || strings.HasPrefix(keyword, "x-")
	})
	if len(unknown) > 0 {
		return nil, fmt.Errorf("%s of its body is not supported", unknown[0])
	}

	return body, nil
}

// fieldsOf are the fields of a body, sorted by name, without the id, which the table gives.
func (d apiDocument) fieldsOf(body map[string]any) ([]field, error) {
	properties := maps.Clone(member(body["properties"]))
	delete(properties, "id")

	names := slices.Sorted(maps.Keys(properties))
	required, _ := body["required"].([]any)
	fields := make([]field, len(names))
	errs := make([]error, len(names))

	for i, name := range names {
		fields[i], errs[i] = d.fieldAt(name, properties[name], slices.Contains(required, any(name)))
	}

	return fields, cmp.Or(cmp.Or(errs...), checkFields(fields))
}

// fieldAt is the field of a property, its references followed.
func (d apiDocument) fieldAt(name string, property any, isRequired bool) (field, error) {
	schema, err := d.at(property)
	if err != nil {
		return field{}, err
	}

	return newField(name, member(schema), isRequired)
}

// at is the part of the document under the names, from a part of it, with each reference followed; nil when there is
// none.
func (d apiDocument) at(part any, names ...string) (any, error) {
	part, err := d.resolved(part)
	if err != nil {
		return nil, err
	}

	for _, name := range names {
		if part, err = d.resolved(member(part)[name]); err != nil {
			return nil, err
		}
	}

	return part, nil
}

// maxReferences stops a reference that leads to itself.
const maxReferences = 8

// resolved is the part that a $ref names, such as #/components/schemas/Product, or the part as it is.
func (d apiDocument) resolved(part any) (any, error) {
	for range maxReferences {
		reference, ok := member(part)["$ref"].(string)
		if !ok {
			return part, nil
		}

		if part = d.target(reference); part == nil {
			return nil, fmt.Errorf("the reference %q leads nowhere in the document", reference)
		}
	}

	return nil, fmt.Errorf("the reference %s leads to itself", asJSON(member(part)["$ref"]))
}

// target is the part at a JSON pointer (RFC 6901), where ~1 is a / and ~0 a ~; nil when there is none.
func (d apiDocument) target(reference string) any {
	pointer, _ := url.PathUnescape(strings.TrimPrefix(reference, "#/"))

	var part any = map[string]any(d)

	for name := range strings.SplitSeq(pointer, "/") {
		part = member(part)[strings.NewReplacer("~1", "/", "~0", "~").Replace(name)]
	}

	return part
}
