package validation

import (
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
	t := reflect.TypeOf(input)

	if t == nil || t.Kind() != reflect.Struct {
		panic(fmt.Sprintf("validation: the input of a route is a struct, not %T", input))
	}

	var rules Rules

	for field := range t.Fields() {
		name := JSONName(field)

		if name == "" {
			continue
		}

		rules = append(rules, compile(t, field, name))
	}

	slices.SortFunc(rules, func(a, b Field) int { return strings.Compare(a.Name, b.Name) })

	return rules
}

// compile reads one field: its kind from its Go type, the rest from its tag.
func compile(input reflect.Type, field reflect.StructField, name string) Field {
	compiled := Parse(name, field.Tag.Get("validate"))
	t := field.Type

	if valueType, isNullable := NullableOf(t); isNullable {
		t = valueType
		compiled.Nullable = true
	}

	kind := kindOf(t)

	if kind == File && compiled.Kind == Image {
		return compiled
	}

	if kind == Any {
		panic(fmt.Sprintf("validation: %s.%s is a %s, which an input cannot hold", input.Name(), field.Name, field.Type))
	}

	if compiled.Kind != Any && compiled.Kind != kind {
		panic(fmt.Sprintf("validation: %s.%s is a %s: the rule %s does not fit it", input.Name(), field.Name,
			field.Type, compiled.Kind.Rule()))
	}

	compiled.Kind = kind

	return compiled
}

// kindOf is the kind of a Go type; Any for a type an input cannot hold.
func kindOf(t reflect.Type) Kind {
	if t == fileType {
		return File
	}

	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	switch t.Kind() {
	case reflect.String:
		return String
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return Integer
	case reflect.Float32, reflect.Float64:
		return Number
	case reflect.Bool:
		return Boolean
	case reflect.Slice:
		return Array
	case reflect.Map:
		return Object
	}

	return Any
}

// NullableOf tells whether t is a nullable.Value[T], and gives T.
func NullableOf(t reflect.Type) (reflect.Type, bool) {
	if t.Kind() != reflect.Struct || t.PkgPath() != nullablePath || !strings.HasPrefix(t.Name(), "Value[") {
		return nil, false
	}

	return t.Field(0).Type.Elem(), true
}

// JSONName is the name of the field in JSON, as encoding/json reads it; "" for a field it skips.
func JSONName(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")

	if !field.IsExported() || name == "-" {
		return ""
	}

	if name == "" {
		return field.Name
	}

	return name
}
