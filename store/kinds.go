package store

import (
	"cmp"
	"encoding"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
)

// kinds gives the kind of each field of the model by its json name, a pointer read as the value it points to.
func kinds(model reflect.Type) map[string]reflect.Kind {
	fields := map[string]reflect.Kind{}

	for field := range model.Fields() {
		addKind(fields, field)
	}

	return fields
}

func addKind(fields map[string]reflect.Kind, field reflect.StructField) {
	name, options, _ := strings.Cut(field.Tag.Get("json"), ",")

	if !field.IsExported() || name == "-" {
		return
	}

	fields[cmp.Or(name, field.Name)] = readKind(field.Type, options)
}

// readKind is the kind that a row converts its values for, or reflect.Invalid for a field that decodes the text of
// the column itself and gets it as it is.
func readKind(field reflect.Type, options string) reflect.Kind {
	kind := valueType(field).Kind()

	if readsText(reflect.PointerTo(valueType(field)), kind, options) {
		return reflect.Invalid
	}

	return kind
}

// readsText tells whether the field decodes the text of the column itself: a type with UnmarshalText and no
// UnmarshalJSON, such as big.Float, or a number field tagged ",string" or whose type has its own UnmarshalJSON.
func readsText(pointer reflect.Type, kind reflect.Kind, options string) bool {
	if pointer.Implements(jsonUnmarshaler) || slices.Contains(strings.Split(options, ","), "string") {
		return slices.Contains(numberKinds, kind)
	}

	return pointer.Implements(textUnmarshaler)
}

var (
	jsonUnmarshaler = reflect.TypeFor[json.Unmarshaler]()
	textUnmarshaler = reflect.TypeFor[encoding.TextUnmarshaler]()
)

// valueType is the type, or the type it points to.
func valueType(field reflect.Type) reflect.Type {
	if field.Kind() == reflect.Pointer {
		return field.Elem()
	}

	return field
}
