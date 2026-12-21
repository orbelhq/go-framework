package console

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/orbelhq/go-framework/internal/noun"
)

// maxExample is the longest text example make api writes: a schema cannot make it allocate more.
const maxExample = 1000

var (
	// enumText is a text value of an enum that make api copies into the code: a word, never Go syntax.
	enumText = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	// formatRules and typeRules turn an OpenAPI field into the rule of its type.
	formatRules = map[string]string{
		"email": "email", "uri": "url", "date": "date", "date-time": "datetime", "uuid": "uuid",
	}
	typeRules = map[string]string{"integer": "integer", "number": "numeric", "boolean": "boolean", "array": "array"}
	goTypes   = map[string]string{"integer": "int", "numeric": "float64", "boolean": "bool", "array": "[]string"}
	// examples are valid values of each rule, for the test of the domain.
	examples = map[string]string{
		"email": `"ada@example.com"`, "url": `"https://example.com"`, "date": `"2026-01-01"`,
		"datetime": `"2026-01-01T20:00:00Z"`,
		"uuid":     `"123e4567-e89b-12d3-a456-426614174000"`, "boolean": "true", "array": `[]string{"Ada"}`,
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
		kind, nullable := property.kind()
		rule := typeRules[kind]

		if format, ok := formatRules[property.Format]; ok {
			rule = format
		} else if rule == "" {
			rule = "string"
		}

		f := field{Go: goName(name), JSON: name, Required: slices.Contains(body.Required, name), Nullable: nullable}
		f.Type, f.Example = cmp.Or(goTypes[rule], "string"), property.example(rule)
		f.Tag = strings.Join(slices.Concat(nullableRule(nullable), formatTag(rule), property.bounds()), ",")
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

	for _, item := range types {
		if name, ok := item.(string); ok && name == "null" {
			nullable = true
		} else if ok {
			kind = name
		}
	}

	return kind, nullable
}

// formatTag is the validate tag of a format such as email; the other rules come from the Go type.
func formatTag(rule string) []string {
	if slices.Contains(slices.Collect(maps.Values(formatRules)), rule) {
		return []string{rule}
	}

	return nil
}

// bounds are the min, max and oneof rules of the schema, as validate tags.
func (s schema) bounds() []string {
	var rules []string

	for _, bound := range []struct {
		rule  string
		value *float64
	}{
		{"min", s.MinLength}, {"min", s.Minimum}, {"min", s.MinItems},
		{"max", s.MaxLength}, {"max", s.Maximum}, {"max", s.MaxItems},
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
