package validation

import (
	"fmt"
	"math"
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
	Name   string
	Kind   Kind
	Format Format
	// Required refuses a missing or empty value; Nullable takes null; Lowercase stores the text in lowercase.
	Required, Nullable, Lowercase bool
	// Min and Max bound the length of a text, the value of a number, the count of an array or the KB of a file.
	Min, Max *float64
	// OneOf lists the values the field takes, when it is set.
	OneOf []string
	// Unique and Exists are the tables of unique= and exists=, "" when the rule is not set.
	Unique, Exists string
}

// Parse compiles the validate tag of a field, "required,max=80,oneof=draft published". It panics on an unknown
// rule or a wrong argument: rules are written in the code, so a typo stops the API when it starts.
func Parse(name, tag string) Field {
	f := Field{Name: name}

	for part := range strings.SplitSeq(tag, ",") {
		rule, argument, _ := strings.Cut(strings.TrimSpace(part), "=")

		if rule == "" {
			continue
		}

		if problem := f.set(rule, argument); problem != "" {
			panic(fmt.Sprintf("validation: %s in %q", problem, tag))
		}
	}

	return f
}

// set adds one rule to the field, or says what is wrong with it.
func (f *Field) set(rule, argument string) string {
	if kind, ok := lookup(kindRules, rule); ok {
		f.Kind = kind

		return ""
	}

	if format, ok := lookup(formatRules, rule); ok {
		f.Format = format

		return ""
	}

	flags := map[string]*bool{"required": &f.Required, "nullable": &f.Nullable, "lowercase": &f.Lowercase}

	if flag, ok := flags[rule]; ok {
		*flag = true

		return ""
	}

	return f.setArgument(rule, argument)
}

// setArgument adds a rule that takes an argument: min, max, oneof, unique or exists.
func (f *Field) setArgument(rule, argument string) string {
	switch rule {
	case "min", "max":
		return f.setBound(rule, argument)
	case "oneof":
		f.OneOf = strings.Fields(argument)

		return missingIf(len(f.OneOf) == 0, "oneof needs its values, such as oneof=draft published")
	case "unique", "exists":
		return f.setTable(rule, argument)
	}

	return "unknown validation rule " + strconv.Quote(rule)
}

func lookup[K comparable](names map[K]string, rule string) (K, bool) {
	for key, name := range names {
		if name == rule {
			return key, true
		}
	}

	return *new(K), false
}

func missingIf(fails bool, message string) string {
	if fails {
		return message
	}

	return ""
}

// setBound reads min=80 or max=80: a finite number.
func (f *Field) setBound(rule, argument string) string {
	number, err := strconv.ParseFloat(argument, 64)
	if err != nil || math.IsInf(number, 0) || math.IsNaN(number) {
		return rule + " takes a number, such as " + rule + "=80, not " + strconv.Quote(argument)
	}

	if rule == "min" {
		f.Min = &number
	} else {
		f.Max = &number
	}

	return ""
}

// setTable reads unique=users or exists=venues: a table name in snake_case.
func (f *Field) setTable(rule, table string) string {
	if !noun.IsSnake(table) {
		return rule + " takes a table name in snake_case, such as " + rule + "=users, not " + strconv.Quote(table)
	}

	if rule == "unique" {
		f.Unique = table
	} else {
		f.Exists = table
	}

	return ""
}

// Tag is the field as a validate tag, its kind first: "string,required,max=80", for orbel routes.
func (f Field) Tag() string {
	rules := []string{f.Kind.Rule(), f.Format.Rule()}

	for _, flag := range []struct {
		on   bool
		rule string
	}{{f.Required, "required"}, {f.Nullable, "nullable"}, {f.Lowercase, "lowercase"}} {
		if flag.on {
			rules = append(rules, flag.rule)
		}
	}

	rules = append(rules, f.boundTags()...)

	if len(f.OneOf) > 0 {
		rules = append(rules, "oneof="+strings.Join(f.OneOf, " "))
	}

	for _, table := range []string{"unique=" + f.Unique, "exists=" + f.Exists} {
		if !strings.HasSuffix(table, "=") {
			rules = append(rules, table)
		}
	}

	return strings.Join(slices.DeleteFunc(rules, func(rule string) bool { return rule == "" }), ",")
}

// boundTags are min= and max= as a validate tag writes them.
func (f Field) boundTags() []string {
	var tags []string

	for _, bound := range []struct {
		value *float64
		rule  string
	}{{f.Min, "min="}, {f.Max, "max="}} {
		if bound.value != nil {
			tags = append(tags, bound.rule+strconv.FormatFloat(*bound.value, 'f', -1, 64))
		}
	}

	return tags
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
	return slices.ContainsFunc(r, func(f Field) bool { return f.Kind == File || f.Kind == Image })
}

// isFile tells whether the value is an upload.
func isFile(value any) bool {
	_, ok := value.(*multipart.FileHeader)

	return ok
}
