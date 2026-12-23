package console

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/orbelhq/go-framework/v2/database"
)

// field is a field of a resource to write: of its params, of its model and of its response, and its column.
type field struct {
	schema

	// Name is its name for the client and its column; Go is the one of the struct field.
	Name, Go string
	// Samples are two valid values in JSON.
	Samples    [2]string
	isRequired bool
}

// fieldTypes are the types that a command line gives to a field, and their schemas.
var fieldTypes = []struct {
	word   string
	schema map[string]any
}{
	{"string", map[string]any{"type": "string", "minLength": 1.0, "maxLength": 255.0}},
	{"email", map[string]any{"type": "string", "format": "email", "maxLength": 254.0}},
	{"url", map[string]any{"type": "string", "format": "uri", "maxLength": 2048.0}},
	{"uuid", map[string]any{"type": "string", "format": "uuid"}},
	{"date", map[string]any{"type": "string", "format": "date"}},
	{"datetime", map[string]any{"type": "string", "format": "date-time"}},
	{"integer", map[string]any{"type": "integer"}},
	{"number", map[string]any{"type": "number"}},
	{"boolean", map[string]any{"type": "boolean"}},
}

// goKinds are the types of Go of the kinds of a schema, columns their types in every database.
var (
	goKinds = map[string]string{"string": "string", "integer": "int", "number": "float64", "boolean": "bool"}
	columns = map[string]string{
		"integer": "BIGINT", "number": "DOUBLE PRECISION", "boolean": "BOOLEAN", "array": "JSON",
	}
)

// parseFields reads the fields of a command line: name:string price:number.
func parseFields(written []string) ([]field, error) {
	fields := make([]field, len(written))
	errs := make([]error, len(written))

	for i, text := range written {
		fields[i], errs[i] = parseField(text)
	}

	return fields, cmp.Or(cmp.Or(errs...), checkFields(fields))
}

// checkFields refuses a resource without a field, or with two fields of the same name.
func checkFields(fields []field) error {
	names := make([]string, len(fields))

	for i, field := range fields {
		names[i] = field.Go
	}

	slices.Sort(names)

	if len(names) == 0 {
		return errors.New("give one field or more, such as name:string")
	}

	if len(slices.Compact(names)) < len(fields) {
		return errors.New("two fields have the same name")
	}

	return nil
}

func parseField(text string) (field, error) {
	name, word, _ := strings.Cut(text, ":")
	words := make([]string, len(fieldTypes))

	for i, known := range fieldTypes {
		words[i] = known.word
	}

	i := slices.Index(words, word)
	if i < 0 {
		return field{}, fmt.Errorf("write the field %q as name:type, with %s", text, strings.Join(words, ", "))
	}

	return newField(name, fieldTypes[i].schema, true)
}

// newField is the field that a schema describes.
func newField(name string, keywords map[string]any, isRequired bool) (field, error) {
	if err := checkFieldName(name); err != nil {
		return field{}, err
	}

	read, err := readSchema(keywords)
	if err != nil {
		return field{}, fmt.Errorf("%s: %w", name, err)
	}

	if isRequired {
		read.refuseEmpty()
	}

	samples, err := read.samples()
	if err != nil {
		return field{}, fmt.Errorf("%s: %w", name, err)
	}

	return field{schema: read, Name: name, Go: goName(name), Samples: samples, isRequired: isRequired}, nil
}

// goType is the type of a value of the field.
func (f field) goType() string {
	switch {
	case f.kind == "array":
		return "[]" + goKinds[f.element]
	case f.format == "date-time":
		return "time.Time"
	}

	return goKinds[f.kind]
}

// isOptional tells whether a row may be stored without the field.
func (f field) isOptional() bool {
	return !f.isRequired || f.isNullable
}

// Stored is the field of the model and of the response.
func (f field) Stored() string {
	return fmt.Sprintf("%s %s `json:%q`", f.Go, pointed(f.goType(), f.isOptional()), f.Name)
}

// Created is the field of CreateParams.
func (f field) Created() string {
	if f.isRequired && !f.isNullable {
		return f.Go + " " + f.goType() + f.tags("", "required")
	}

	return f.Updated()
}

// Updated is the field of UpdateParams: one that the client did not send is left out of the change, and null clears one
// that takes null.
func (f field) Updated() string {
	if f.isNullable {
		return fmt.Sprintf("%s nullable.Value[%s]%s", f.Go, f.goType(), f.tags(",omitzero"))
	}

	return f.Go + " " + pointed(f.goType(), true) + f.tags(",omitzero")
}

// pointed is a pointer to the type when the field may be absent; a list is nil by itself.
func pointed(kind string, isOptional bool) string {
	if isOptional && !strings.HasPrefix(kind, "[]") {
		return "*" + kind
	}

	return kind
}

// tags are the json tag, with its option, and the validate tag of the field, with its first rules.
func (f field) tags(option string, first ...string) string {
	rules := strings.Join(append(first, f.rules()...), ",")
	if rules != "" {
		rules = fmt.Sprintf(" validate:%q", rules)
	}

	return fmt.Sprintf(" `json:%q%s`", f.Name+option, rules)
}

// rules are the rules of a validate tag that the schema asks for beside the type.
func (f field) rules() []string {
	format := strings.TrimSuffix(f.format, "date-time")
	rules := []string{strings.Replace(format, "uri", "url", 1), limitRule("min=", f.least), limitRule("max=", f.most)}

	if len(f.values) > 0 {
		rules = append(rules, "oneof="+strings.Join(f.choices(), " "))
	}

	return slices.DeleteFunc(rules, func(rule string) bool { return rule == "" })
}

func limitRule(rule string, limit *float64) string {
	if limit == nil {
		return ""
	}

	return rule + decimal(*limit)
}

// choices are the values of the enum, as a validate tag writes them.
func (f field) choices() []string {
	choices := make([]string, len(f.values))

	for i, value := range f.values {
		number, isNumber := value.(float64)
		choices[i] = fmt.Sprint(value)

		if isNumber {
			choices[i] = decimal(number)
		}
	}

	return choices
}

func decimal(number float64) string {
	return strconv.FormatFloat(number, 'f', -1, 64)
}

// Column is the column of the field in a CREATE TABLE of the dialect.
func (f field) Column(dialect database.Dialect) string {
	column := dialect.Quote(f.Name) + " " + f.columnType(dialect)
	if f.isOptional() {
		return column
	}

	return column + " NOT NULL"
}

func (f field) columnType(dialect database.Dialect) string {
	if f.format == "date-time" {
		return dialect.TimeType()
	}

	return cmp.Or(columns[f.kind], f.textType())
}

// longestIndexed is the longest text that MySQL indexes whole: a longer one, or one without a bound, is a TEXT.
const longestIndexed = 255

// textLengths are the lengths of the texts of a format. A date stays a text: a driver would read a DATE as a time.
var textLengths = map[string]int{"date": len("2026-01-01"), "uuid": 36}

func (f field) textType() string {
	_, most := f.limits()

	if len(f.values) > 0 {
		most = longestIndexed
	}

	length := cmp.Or(textLengths[f.format], int(min(most, math.MaxInt32)))
	if length > longestIndexed {
		return "TEXT"
	}

	return fmt.Sprintf("VARCHAR(%d)", length)
}
