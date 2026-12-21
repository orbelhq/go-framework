package validation

import (
	"fmt"
	"mime/multipart"
	"reflect"
	"slices"
	"strings"
)

var (
	fileType     = reflect.TypeFor[*multipart.FileHeader]()
	nullableType = reflect.TypeFor[interface{ ValueType() reflect.Type }]()
)

// RulesOf reads the rules of a struct from the types and the validate tags of its fields, named by their json
// tags. The type of a field gives its rule: string, integer, numeric, boolean, array, or file for a
// *multipart.FileHeader. The validate tag adds the others, separated by commas:
//
//	type CreateParams struct {
//		Email string `json:"email" validate:"required,email,unique=users"`
//		Name  string `json:"name" validate:"required,max=80"`
//		Sort  string `json:"sort,omitempty" validate:"oneof=id -id"`
//	}
//
// It panics on a value that is not a struct, a field type it cannot read or an unknown rule: the inputs are
// written in the code, so a typo stops the API when it starts.
func RulesOf(input any) Rules {
	t := reflect.TypeOf(input)

	if t == nil || t.Kind() != reflect.Struct {
		panic(fmt.Sprintf("orbel: the input of a route is a struct, not %T", input))
	}

	rules := Rules{}

	for i := range t.NumField() {
		field := t.Field(i)
		name := JSONName(field)

		if name == "" {
			continue
		}

		field, fieldRules := unwrapNullable(field, tagRules(field.Tag.Get("validate")))

		// image checks the file itself, with a message of its own.
		if kind := typeRule(t, field); kind != "file" || !slices.Contains(fieldRules, "image") {
			fieldRules = append([]string{kind}, fieldRules...)
		}

		rules[name] = strings.Join(fieldRules, "|")
		Parse(rules[name])
	}

	return rules
}

// unwrapNullable gives a data.Nullable field the type of its value and the rule nullable: it takes null too.
func unwrapNullable(field reflect.StructField, rules []string) (reflect.StructField, []string) {
	if !field.Type.Implements(nullableType) {
		return field, rules
	}

	field.Type = reflect.Zero(field.Type).Interface().(interface{ ValueType() reflect.Type }).ValueType()

	return field, append([]string{"nullable"}, slices.DeleteFunc(rules, isNullable)...)
}

func isNullable(rule string) bool {
	return rule == "nullable"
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

func typeRule(input reflect.Type, field reflect.StructField) string {
	t := field.Type

	if t == fileType {
		return "file"
	}

	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	switch t.Kind() {
	case reflect.String:
		return "string"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return "integer"
	case reflect.Float32, reflect.Float64:
		return "numeric"
	case reflect.Bool:
		return "boolean"
	case reflect.Slice, reflect.Map:
		return "array"
	}

	panic(fmt.Sprintf("orbel: %s.%s is a %s, which an input cannot hold", input.Name(), field.Name, field.Type))
}

// tagRules turns "required,max=80,oneof=draft published" into required, max:80 and in:draft,published.
func tagRules(tag string) []string {
	var rules []string

	for part := range strings.SplitSeq(tag, ",") {
		name, argument, _ := strings.Cut(strings.TrimSpace(part), "=")

		switch {
		case name == "":
			continue
		case name == "oneof":
			rules = append(rules, "in:"+strings.Join(strings.Fields(argument), ","))
		case argument != "":
			rules = append(rules, name+":"+argument)
		default:
			rules = append(rules, name)
		}
	}

	return rules
}
