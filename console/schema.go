package console

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

var (
	// formatRules and typeRules turn an OpenAPI field into the rule of its type.
	formatRules = map[string]string{"email": "email", "uri": "url", "date": "date", "uuid": "uuid"}
	typeRules   = map[string]string{"integer": "integer", "number": "numeric", "boolean": "boolean", "array": "array"}
	goTypes     = map[string]string{"integer": "int", "numeric": "float64", "boolean": "bool", "array": "[]string"}
	// examples are valid values of each rule, for the test of the domain.
	examples = map[string]string{
		"email": `"ada@example.com"`, "url": `"https://example.com"`, "date": `"2026-01-01"`,
		"uuid": `"123e4567-e89b-12d3-a456-426614174000"`, "boolean": "true", "array": `[]string{"Ada"}`,
	}
)

// schemaFields turns the properties of the JSON body of a POST into the fields of the model, sorted by name.
func schemaFields(body schema) []field {
	var fields []field

	for _, name := range slices.Sorted(maps.Keys(body.Properties)) {
		if !fieldName.MatchString(name) || name == "id" {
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

	if len(s.Enum) > 0 {
		values := make([]string, len(s.Enum))

		for i, value := range s.Enum {
			values[i] = fmt.Sprint(value)
		}

		rules = append(rules, "oneof="+strings.Join(values, " "))
	}

	return rules
}

// example is a Go value that passes the rules of the schema.
func (s schema) example(rule string) string {
	if len(s.Enum) > 0 {
		if value, ok := s.Enum[0].(string); ok {
			return strconv.Quote(value)
		}

		return fmt.Sprint(s.Enum[0])
	}

	switch rule {
	case "integer":
		return strconv.Itoa(int(within(1, s.Minimum, s.Maximum)))
	case "numeric":
		return strconv.FormatFloat(within(1.5, s.Minimum, s.Maximum), 'f', -1, 64)
	case "string":
		return strconv.Quote(strings.Repeat("a", int(within(3, s.MinLength, s.MaxLength))))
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
