package validation

import (
	"fmt"
	"mime/multipart"
	"slices"
	"strconv"
	"strings"

	"github.com/orbelhq/go-framework/internal/noun"
)

// Kind is the type of the value a field takes.
type Kind uint8

// The kinds of a field. Any takes every value: a field read from a tag without a type rule.
const (
	Any Kind = iota
	String
	Integer
	Number
	Boolean
	Array
	Object
	File
	Image
)

// Format is the format of a text field.
type Format uint8

// The formats of a text field.
const (
	NoFormat Format = iota
	Email
	URL
	Date
	DateTime
	UUID
)

// kindRules and formatRules are the names of the kinds and formats in a validate tag.
var (
	kindRules = map[Kind]string{
		String: "string", Integer: "integer", Number: "numeric", Boolean: "boolean", Array: "array",
		Object: "object", File: "file", Image: "image",
	}
	formatRules = map[Format]string{Email: "email", URL: "url", Date: "date", DateTime: "datetime", UUID: "uuid"}
)

// Rule is the name of the kind in a validate tag: "numeric" for Number, "" for Any.
func (k Kind) Rule() string {
	return kindRules[k]
}

// Rule is the name of the format in a validate tag: "datetime" for DateTime, "" for NoFormat.
func (f Format) Rule() string {
	return formatRules[f]
}

// Field is the compiled rules of one field of an input: read once from its Go type and its validate tag, then
// checked on each request without parsing anything.
type Field struct {
	// Name is the name of the field in JSON.
	Name string
	Kind Kind
	// Elements is the kind of the elements of an array, Any when its Go type does not tell it.
	Elements Kind
	Format   Format
	// Required refuses a missing or empty value; Nullable takes null; Lowercase stores the text in lowercase.
	Required, Nullable, Lowercase bool
	// Min and Max bound the length of a text, the value of a number, the count of an array or of an
	// object, or the KB of a file.
	Min, Max *float64
	// OneOf lists the values the field takes, when it is set.
	OneOf []string
	// Unique and Exists are the tables of unique= and exists=, "" when the rule is not set.
	Unique, Exists string
}

// kindsByRule and formatsByRule are the kind and the format of each name of a validate tag.
var (
	kindsByRule   = inverse(kindRules)
	formatsByRule = inverse(formatRules)
)

// argumentSetters add the rules that take an argument, and say what is wrong with it.
var argumentSetters = map[string]func(f *Field, rule, argument string) string{
	"min": (*Field).setBound, "max": (*Field).setBound, "oneof": (*Field).setOneOf,
	"unique": (*Field).setTable, "exists": (*Field).setTable,
}

// inverse maps each value of a map with distinct values to its key.
func inverse[K, V comparable](names map[K]V) map[V]K {
	keys := make(map[V]K, len(names))

	for key, name := range names {
		keys[name] = key
	}

	return keys
}

// Parse compiles the validate tag of a field, "required,max=80,oneof=draft published". It panics on an unknown
// rule or a wrong argument: rules are written in the code, so a typo stops the API when it starts.
func Parse(name, tag string) Field {
	f := Field{Name: name}

	for part := range strings.SplitSeq(tag, ",") {
		f.apply(tag, part)
	}

	return f
}

// apply adds one rule of the tag to the field, "max=80"; an empty rule adds nothing.
func (f *Field) apply(tag, part string) {
	rule, argument, _ := strings.Cut(strings.TrimSpace(part), "=")

	if problem := f.set(rule, argument); problem != "" {
		panic(fmt.Sprintf("validation: %s in %q", problem, tag))
	}
}

// set adds one rule to the field, or says what is wrong with it.
func (f *Field) set(rule, argument string) string {
	if rule == "" || f.setName(rule) {
		return ""
	}

	return f.setArgument(rule, argument)
}

// setName sets a rule without argument, a kind, a format or a flag, and tells whether the rule is one of them.
func (f *Field) setName(rule string) bool {
	return f.setKind(rule) || f.setFormat(rule) || f.setFlag(rule)
}

// setKind sets the kind of a rule such as integer, and tells whether the rule is a kind.
func (f *Field) setKind(rule string) bool {
	kind, ok := kindsByRule[rule]
	if ok {
		f.Kind = kind
	}

	return ok
}

// setFormat sets the format of a rule such as email, and tells whether the rule is a format.
func (f *Field) setFormat(rule string) bool {
	format, ok := formatsByRule[rule]
	if ok {
		f.Format = format
	}

	return ok
}

// setFlag sets required, nullable or lowercase, and tells whether the rule is one of them.
func (f *Field) setFlag(rule string) bool {
	flag, ok := map[string]*bool{"required": &f.Required, "nullable": &f.Nullable, "lowercase": &f.Lowercase}[rule]
	if ok {
		*flag = true
	}

	return ok
}

// setArgument adds a rule that takes an argument: min, max, oneof, unique or exists.
func (f *Field) setArgument(rule, argument string) string {
	setter, known := argumentSetters[rule]
	if !known {
		return "unknown validation rule " + strconv.Quote(rule)
	}

	return setter(f, rule, argument)
}

// when is the text when the condition holds, "" otherwise.
func when(holds bool, text string) string {
	if holds {
		return text
	}

	return ""
}

// setBound reads min=80 or max=80: a finite number.
func (f *Field) setBound(rule, argument string) string {
	number, err := strconv.ParseFloat(argument, 64)
	if err != nil || !isFinite(number) {
		return rule + " takes a number, such as " + rule + "=80, not " + strconv.Quote(argument)
	}

	*map[string]**float64{"min": &f.Min, "max": &f.Max}[rule] = &number

	return ""
}

// setOneOf reads oneof=draft published: the values, separated by spaces.
func (f *Field) setOneOf(_, argument string) string {
	f.OneOf = strings.Fields(argument)

	return when(len(f.OneOf) == 0, "oneof needs its values, such as oneof=draft published")
}

// setTable reads unique=users or exists=venues: a table name in snake_case.
func (f *Field) setTable(rule, table string) string {
	if !noun.IsSnake(table) {
		return rule + " takes a table name in snake_case, such as " + rule + "=users, not " + strconv.Quote(table)
	}

	*map[string]*string{"unique": &f.Unique, "exists": &f.Exists}[rule] = table

	return ""
}

// Tag is the field as a validate tag, its kind first: "string,required,max=80", for orbel routes.
func (f Field) Tag() string {
	rules := []string{
		f.Kind.Rule(), f.Format.Rule(),
		when(f.Required, "required"), when(f.Nullable, "nullable"), when(f.Lowercase, "lowercase"),
		boundTag("min=", f.Min), boundTag("max=", f.Max),
		when(len(f.OneOf) > 0, "oneof="+strings.Join(f.OneOf, " ")),
		when(f.Unique != "", "unique="+f.Unique), when(f.Exists != "", "exists="+f.Exists),
	}

	return strings.Join(slices.DeleteFunc(rules, func(rule string) bool { return rule == "" }), ",")
}

// boundTag is min= or max= as a validate tag writes it, "" without the bound.
func boundTag(rule string, bound *float64) string {
	if bound == nil {
		return ""
	}

	return rule + strconv.FormatFloat(*bound, 'f', -1, 64)
}

// Rules are the compiled fields of an input, sorted by name.
type Rules []Field

// Field returns the field of that name.
func (r Rules) Field(name string) (Field, bool) {
	i, found := slices.BinarySearchFunc(r, name, func(f Field, name string) int { return strings.Compare(f.Name, name) })

	if !found {
		return Field{}, false
	}

	return r[i], true
}

// TakesFiles tells whether a field is a file or an image.
func (r Rules) TakesFiles() bool {
	return slices.ContainsFunc(r, Field.isUpload)
}

// isUpload tells whether the field takes a file or an image.
func (f Field) isUpload() bool {
	return f.Kind == File || f.Kind == Image
}

// isFile tells whether the value is an upload.
func isFile(value any) bool {
	_, ok := value.(*multipart.FileHeader)

	return ok
}
