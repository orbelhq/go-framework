package console

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/orbelhq/go-framework/internal/noun"
	"github.com/orbelhq/go-framework/internal/validation"
)

// maxExample is the longest text example make api writes: a schema cannot make it allocate more.
const maxExample = 1000

var (
	// enumText is a text value of an enum that make api copies into the code: a word, never Go syntax.
	enumText = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	// goTypes is the Go type of the fields of each rule, string by default.
	goTypes = map[string]string{
		"integer": "int", "numeric": "float64", "boolean": "bool", "array": "[]string", "object": "map[string]any",
	}
	// examples are valid values of each rule, for the test of the domain.
	examples = map[string]string{
		"email": `"ada@example.com"`, "url": `"https://example.com"`, "date": `"2026-01-01"`,
		"datetime": `"2026-01-01T20:00:00Z"`,
		"uuid":     `"123e4567-e89b-12d3-a456-426614174000"`, "boolean": "true", "array": `[]string{"Ada"}`,
		"object": `map[string]any{"name": "Ada"}`,
	}
)

// schemaFields turns the properties of the JSON body of a POST into the fields of the model, sorted by name.
func schemaFields(body schema) []field {
	var fields []field

	for _, name := range slices.Sorted(maps.Keys(body.Properties)) {
		if !noun.IsSnake(name) || name == "id" {
			continue
		}

		property := body.Properties[name]
		schemaType, nullable := property.kind()
		kind, format := validation.FromSchema(schemaType, property.Format)
		rule := cmp.Or(format.Rule(), kind.Rule())

		f := field{Go: goName(name), JSON: name, Required: slices.Contains(body.Required, name), Nullable: nullable}
		f.Type, f.Example = cmp.Or(goTypes[rule], "string"), property.example(rule)
		f.Tag = strings.Join(slices.Concat(nullableRule(nullable), formatTag(format), property.bounds()), ",")
		fields = append(fields, f)
	}

	return fields
}

// kind is the type of the schema without null, and whether null is allowed: "string" or ["string", "null"].
func (s schema) kind() (string, bool) {
	types, ok := s.Type.([]any)

	if !ok {
		types = []any{s.Type}
	}

	kind, nullable := "string", false

	for _, element := range types {
		if name, ok := element.(string); ok && name == "null" {
			nullable = true
		} else if ok {
			kind = name
		}
	}

	return kind, nullable
}

// formatTag is the validate tag of a format such as email; the other rules come from the Go type.
func formatTag(format validation.Format) []string {
	if format == validation.NoFormat {
		return nil
	}

	return []string{format.Rule()}
}

// bounds are the min, max and oneof rules of the schema, as validate tags.
func (s schema) bounds() []string {
	var rules []string

	for _, bound := range []struct {
		rule  string
		value *float64
	}{
		{"min", s.MinLength}, {"min", s.Minimum}, {"min", s.MinEntries},
		{"max", s.MaxLength}, {"max", s.Maximum}, {"max", s.MaxEntries},
	} {
		if bound.value != nil {
			rules = append(rules, bound.rule+"="+strconv.FormatFloat(*bound.value, 'f', -1, 64))
		}
	}

	if values := s.enum(); len(values) > 0 {
		rules = append(rules, "oneof="+strings.Join(values, " "))
	}

	return rules
}

// enum is the values of the enum as text, when every one is a word or a finite number; nil otherwise, as a value
// written in the generated code must never be code.
func (s schema) enum() []string {
	values := make([]string, len(s.Enum))

	for i, value := range s.Enum {
		switch value := value.(type) {
		case string:
			if !enumText.MatchString(value) {
				return nil
			}

			values[i] = value
		case float64:
			values[i] = strconv.FormatFloat(value, 'f', -1, 64)
		default:
			return nil
		}
	}

	return values
}

// example is a Go value that passes the rules of the schema.
func (s schema) example(rule string) string {
	if values := s.enum(); len(values) > 0 {
		if _, isText := s.Enum[0].(string); isText {
			return strconv.Quote(values[0])
		}

		return values[0]
	}

	switch rule {
	case "integer":
		return strconv.Itoa(int(within(1, s.Minimum, s.Maximum)))
	case "numeric":
		return strconv.FormatFloat(within(1.5, s.Minimum, s.Maximum), 'f', -1, 64)
	case "string":
		return strconv.Quote(strings.Repeat("a", int(min(max(within(3, s.MinLength, s.MaxLength), 0), maxExample))))
	}

	return examples[rule]
}

// within keeps value between the bounds that are set.
func within(value float64, low, high *float64) float64 {
	if low != nil {
		value = max(value, *low)
	}

	if high != nil {
		value = min(value, *high)
	}

	return value
}

func nullableRule(nullable bool) []string {
	if nullable {
		return []string{"nullable"}
	}

	return nil
}
