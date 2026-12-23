package validation

import (
	"cmp"
	"fmt"
	"mime/multipart"
	"reflect"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/nullable"
)

var (
	fileType = reflect.TypeFor[*multipart.FileHeader]()
	// nullablePath is the package of nullable.Value, whose instances are named Value[T].
	nullablePath = reflect.TypeFor[nullable.Value[any]]().PkgPath()
)

// RulesOf compiles the rules of a struct from the types and the validate tags of its fields, named by their json
// tags. The type of a field gives its kind: string, integer, numeric, boolean, array for a slice, object for a
// map, or file for a *multipart.FileHeader, an image with the rule image. A nullable.Value field takes null. The
// validate tag adds the other rules, separated by commas:
//
//	type CreateParams struct {
//		Email string `json:"email" validate:"required,email,unique=users"`
//		Name  string `json:"name" validate:"required,max=80"`
//		Sort  string `json:"sort,omitempty" validate:"oneof=id -id"`
//	}
//
// It panics on a value that is not a struct, a field type it cannot read, a rule of a kind that is not the type of
// the field, or an unknown rule: the inputs are written in the code, so a typo stops the API when it starts.
func RulesOf(input any) Rules {
	t := structOf(input)

	var rules Rules

	for field := range t.Fields() {
		rules = slices.Concat(rules, compileNamed(t, field))
	}

	slices.SortFunc(rules, func(a, b Field) int { return strings.Compare(a.Name, b.Name) })

	return rules
}

// structOf is the type of a struct input; it panics on another value.
func structOf(input any) reflect.Type {
	t := reflect.TypeOf(input)
	if t == nil || t.Kind() != reflect.Struct {
		panic(fmt.Sprintf("validation: the input of a route is a struct, not %T", input))
	}

	return t
}

// compileNamed is the compiled field, none for a field that JSON skips.
func compileNamed(input reflect.Type, field reflect.StructField) []Field {
	name := JSONName(field)
	if name == "" {
		return nil
	}

	return []Field{compile(input, field, name)}
}

// compile reads one field: its kind from its Go type, the rest from its tag.
func compile(input reflect.Type, field reflect.StructField, name string) Field {
	compiled := Parse(name, field.Tag.Get("validate"))
	_, isNullable := NullableOf(field.Type)
	compiled.Nullable = compiled.Nullable || isNullable
	compiled.Kind = kindFor(input, field, compiled.Kind)
	compiled.Elements = elementsOf(valueTypeOf(field.Type))

	return compiled
}

// elementsOf is the kind of the elements of a slice, through a pointer; Any for another type.
func elementsOf(t reflect.Type) Kind {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if t.Kind() != reflect.Slice {
		return Any
	}

	return kindOf(t.Elem())
}

// kindFor is the kind of the field: that of its Go type, or image for a file with the rule image. It panics on a
// type an input cannot hold, and on a kind rule that is not the kind of the type.
func kindFor(input reflect.Type, field reflect.StructField, rule Kind) Kind {
	kind := kindOf(valueTypeOf(field.Type))
	if kind == File && rule == Image {
		return Image
	}

	panicOnUnreadable(input, field, kind)
	panicOnNestedRules(input, field)
	panicOnWrongRule(input, field, kind, rule)

	return kind
}

// valueTypeOf is T for a nullable.Value[T], the type itself otherwise.
func valueTypeOf(t reflect.Type) reflect.Type {
	valueType, isNullable := NullableOf(t)
	if isNullable {
		return valueType
	}

	return t
}

// panicOnUnreadable panics on a field whose type an input cannot hold.
func panicOnUnreadable(input reflect.Type, field reflect.StructField, kind Kind) {
	if kind == Any {
		panic(fmt.Sprintf("validation: %s.%s is a %s, which an input cannot hold", input.Name(), field.Name, field.Type))
	}
}

// panicOnNestedRules panics on a list or a map of structs whose fields have rules, which nothing would check: only the
// fields of the input itself have rules.
func panicOnNestedRules(input reflect.Type, field reflect.StructField) {
	element := elementTypeOf(valueTypeOf(field.Type))
	if element.Kind() != reflect.Struct {
		return
	}

	nested := reflect.VisibleFields(element)
	if index := slices.IndexFunc(nested, hasRules); index >= 0 {
		panic(fmt.Sprintf("validation: %s.%s has rules on %s, which are not checked in a list or a map: check them "+
			"in the handler", input.Name(), field.Name, nested[index].Name))
	}
}

// hasRules tells whether the field has a validate tag.
func hasRules(field reflect.StructField) bool {
	_, found := field.Tag.Lookup("validate")

	return found
}

// elementTypeOf is the type of the elements of a list or a map, through the pointers and the lists of lists.
func elementTypeOf(t reflect.Type) reflect.Type {
	for slices.Contains([]reflect.Kind{reflect.Pointer, reflect.Slice, reflect.Map}, t.Kind()) && t != fileType {
		t = t.Elem()
	}

	return t
}

// panicOnWrongRule panics on a kind rule that is not the kind of the type of the field.
func panicOnWrongRule(input reflect.Type, field reflect.StructField, kind, rule Kind) {
	if rule != Any && rule != kind {
		panic(fmt.Sprintf("validation: %s.%s is a %s: the rule %s does not fit it", input.Name(), field.Name,
			field.Type, rule.Rule()))
	}
}

// kindsOfGo are the kinds of the Go kinds that an input holds.
var kindsOfGo = map[reflect.Kind]Kind{
	reflect.String: String, reflect.Bool: Boolean, reflect.Slice: Array, reflect.Map: Object,
	reflect.Int: Integer, reflect.Int8: Integer, reflect.Int16: Integer, reflect.Int32: Integer, reflect.Int64: Integer,
	reflect.Float32: Number, reflect.Float64: Number,
}

// kindOf is the kind of a Go type, through a pointer; Any for a type an input cannot hold.
func kindOf(t reflect.Type) Kind {
	if t == fileType {
		return File
	}

	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	return kindsOfGo[t.Kind()]
}

// NullableOf tells whether t is a nullable.Value[T], and gives T.
func NullableOf(t reflect.Type) (reflect.Type, bool) {
	if !isNullableValue(t) {
		return nil, false
	}

	return t.Field(0).Type.Elem(), true
}

// isNullableValue tells whether t is an instance of nullable.Value.
func isNullableValue(t reflect.Type) bool {
	return t.Kind() == reflect.Struct && t.PkgPath() == nullablePath && strings.HasPrefix(t.Name(), "Value[")
}

// JSONName is the name of the field in JSON, as encoding/json reads it; "" for a field it skips.
func JSONName(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	if !field.IsExported() || name == "-" {
		return ""
	}

	return cmp.Or(name, field.Name)
}
