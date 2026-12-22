package console

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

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
		fields = append(fields, body.field(name)...)
	}

	return fields
}

// field is the field of the property, none for a property that cannot be a field, such as id.
func (s schema) field(name string) []field {
	if !isFieldName(name) {
		return nil
	}

	return []field{s.Properties[name].fieldOf(name, slices.Contains(s.Required, name))}
}

// fieldOf is the field that the property schema describes.
func (s schema) fieldOf(name string, required bool) field {
	schemaType, nullable := s.kind()
	kind, format := validation.FromSchema(schemaType, s.Format)
	rule := cmp.Or(format.Rule(), kind.Rule())

	return field{
		Go: goName(name), JSON: name, Required: required, Nullable: nullable,
		Type: cmp.Or(goTypes[rule], "string"), Example: s.example(rule),
		Tag: strings.Join(slices.Concat(nullableRule(nullable), formatTag(format), s.bounds()), ","),
	}
}

// kind is the type of the schema without null, and whether null is allowed: "string" or ["string", "null"].
func (s schema) kind() (string, bool) {
	types, ok := s.Type.([]any)
	if !ok {
		types = []any{s.Type}
	}

	kind := "string"

	for _, element := range types {
		kind = typeName(element, kind)
	}

	return kind, slices.Contains(types, any("null"))
}

// typeName is the name of a type of the schema other than null, or kind.
func typeName(element any, kind string) string {
	if name, ok := element.(string); ok && name != "null" {
		return name
	}

	return kind
}

// formatTag is the validate tag of a format such as email; the other rules come from the Go type.
func formatTag(format validation.Format) []string {
	if format == validation.NoFormat {
		return nil
	}

	return []string{format.Rule()}
}

// schemaBound is a bound of a schema and the rule that checks it.
type schemaBound struct {
	rule  string
	value *float64
}

// tag is the validate tag of the bound, none when the schema does not set it.
func (b schemaBound) tag() []string {
	if b.value == nil {
		return nil
	}

	return []string{b.rule + "=" + strconv.FormatFloat(*b.value, 'f', -1, 64)}
}

// bounds are the min, max and oneof rules of the schema, as validate tags.
func (s schema) bounds() []string {
	var rules []string

	for _, bound := range []schemaBound{
		{"min", s.MinLength}, {"min", s.Minimum}, {"min", s.MinEntries},
		{"max", s.MaxLength}, {"max", s.Maximum}, {"max", s.MaxEntries},
	} {
		rules = append(rules, bound.tag()...)
	}

	return append(rules, oneOfTag(s.enum())...)
}

// oneOfTag is the oneof rule of the values, none without values.
func oneOfTag(values []string) []string {
	if len(values) == 0 {
		return nil
	}

	return []string{"oneof=" + strings.Join(values, " ")}
}

// enum is the values of the enum as text, when every one is a word or a finite number; nil otherwise, as a value
// written in the generated code must never be code.
func (s schema) enum() []string {
	values := make([]string, 0, len(s.Enum))

	for _, value := range s.Enum {
		values = append(values, enumValue(value)...)
	}

	if len(values) < len(s.Enum) {
		return nil
	}

	return values
}

// enumValue is the text of a value of an enum, none when it cannot be written in code.
func enumValue(value any) []string {
	switch value := value.(type) {
	case string:
		return enumWord(value)
	case float64:
		return []string{strconv.FormatFloat(value, 'f', -1, 64)}
	}

	return nil
}

// enumWord is the word, none when it is not one.
func enumWord(value string) []string {
	if !enumText.MatchString(value) {
		return nil
	}

	return []string{value}
}

// boundedExamples write the example of the rules that the bounds of the schema change.
var boundedExamples = map[string]func(s schema) string{
	"integer": func(s schema) string { return strconv.Itoa(int(within(1, s.Minimum, s.Maximum))) },
	"numeric": func(s schema) string { return strconv.FormatFloat(within(1.5, s.Minimum, s.Maximum), 'f', -1, 64) },
	"string": func(s schema) string {
		return strconv.Quote(strings.Repeat("a", int(min(max(within(3, s.MinLength, s.MaxLength), 0), maxExample))))
	},
}

// example is a Go value that passes the rules of the schema.
func (s schema) example(rule string) string {
	if values := s.enum(); len(values) > 0 {
		return s.enumExample(values[0])
	}

	if write, ok := boundedExamples[rule]; ok {
		return write(s)
	}

	return examples[rule]
}

// enumExample is the first value of the enum, quoted when it is text.
func (s schema) enumExample(first string) string {
	if _, isText := s.Enum[0].(string); isText {
		return strconv.Quote(first)
	}

	return first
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
