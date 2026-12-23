package orbel

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/orbelhq/go-framework/internal/jsonconv"
	"github.com/orbelhq/go-framework/internal/validation"
)

var (
	timeType      = reflect.TypeFor[time.Time]()
	marshalerType = reflect.TypeFor[json.Marshaler]()
	// scalarTypes are the JSON Schema types of the Go kinds that JSON writes as a scalar.
	scalarTypes = map[reflect.Kind]string{
		reflect.String: "string", reflect.Bool: "boolean", reflect.Float32: "number", reflect.Float64: "number",
		reflect.Int: "integer", reflect.Int8: "integer", reflect.Int16: "integer", reflect.Int32: "integer",
		reflect.Int64: "integer", reflect.Uint: "integer", reflect.Uint8: "integer", reflect.Uint16: "integer",
		reflect.Uint32: "integer", reflect.Uint64: "integer",
	}
)

// valueSchema is the JSON schema of a Go value, read from its type as encoding/json encodes it: the value only
// tells the type behind an interface, such as the values of an orbel.JSON. It is false for a type that JSON cannot
// encode, such as a func or a channel; the schema is then incomplete. seen stops a type that holds itself.
func valueSchema(value reflect.Value, seen map[reflect.Type]bool) (JSON, bool) {
	if !value.IsValid() {
		return JSON{"type": "null"}, true
	}

	if value.Type() == timeType {
		return JSON{"type": "string", "format": "date-time"}, true
	}

	return wrappedSchema(value, seen)
}

// wrappedSchema is the nullable schema of what a pointer or a nullable.Value holds, or the schema of another value.
func wrappedSchema(value reflect.Value, seen map[reflect.Type]bool) (JSON, bool) {
	if inner, isWrapped := wrappedType(value.Type()); isWrapped {
		return nullableSchema(reflect.Zero(inner), seen)
	}

	return dynamicSchema(value, seen)
}

// wrappedType is T for a nullable.Value[T] or a *T.
func wrappedType(t reflect.Type) (reflect.Type, bool) {
	if valueType, isNullable := validation.NullableOf(t); isNullable {
		return valueType, true
	}

	if t.Kind() == reflect.Pointer {
		return t.Elem(), true
	}

	return nil, false
}

// dynamicSchema is the schema of the value behind an interface, any value for a type that encodes itself or that
// holds itself, the schema of its kind otherwise.
func dynamicSchema(value reflect.Value, seen map[reflect.Type]bool) (JSON, bool) {
	if value.Kind() == reflect.Interface {
		return valueSchema(value.Elem(), seen)
	}

	if isOpaque(value.Type(), seen) {
		return JSON{}, true
	}

	return kindSchema(value, seen)
}

// isOpaque tells whether the schema cannot read the type: it encodes itself, or holds itself.
func isOpaque(t reflect.Type, seen map[reflect.Type]bool) bool {
	return t.Implements(marshalerType) || seen[t]
}

// nullableSchema is the schema of the value, or null.
func nullableSchema(value reflect.Value, seen map[reflect.Type]bool) (JSON, bool) {
	schema, ok := valueSchema(value, seen)

	if kind, isText := schema["type"].(string); ok && isText {
		schema["type"] = []string{kind, "null"}
	}

	return schema, ok
}

// kindSchema is the schema of a scalar, a list, a map or a struct.
func kindSchema(value reflect.Value, seen map[reflect.Type]bool) (JSON, bool) {
	if scalar, isScalar := scalarTypes[value.Kind()]; isScalar {
		return JSON{"type": scalar}, true
	}

	return compositeSchema(value, seen)
}

// compositeSchema is the schema of a slice, an array, a map or a struct; false for another kind.
func compositeSchema(value reflect.Value, seen map[reflect.Type]bool) (JSON, bool) {
	switch value.Kind() {
	case reflect.Slice, reflect.Array:
		return listSchema(value, seen)
	case reflect.Map:
		return mapSchema(value, seen)
	}

	return structSchema(value, seen)
}

// listSchema is an array of the schema of its elements; []byte is base64 text, as encoding/json writes it.
func listSchema(value reflect.Value, seen map[reflect.Type]bool) (JSON, bool) {
	if value.Type().Elem().Kind() == reflect.Uint8 {
		return JSON{"type": "string", "contentEncoding": "base64"}, true
	}

	element := reflect.Zero(value.Type().Elem())

	if value.Len() > 0 {
		element = value.Index(0)
	}

	elements, ok := valueSchema(element, seen)

	return JSON{"type": "array", "items": elements}, ok
}

// mapSchema is an object: the schema of each key of the value for a map of any value, such as orbel.JSON, else the
// schema of its values.
func mapSchema(value reflect.Value, seen map[reflect.Type]bool) (JSON, bool) {
	if value.Type().Elem().Kind() == reflect.Interface {
		return propertiesSchema(value, seen)
	}

	values, ok := valueSchema(reflect.Zero(value.Type().Elem()), seen)

	return JSON{"type": "object", "additionalProperties": values}, ok
}

// propertiesSchema is an object with a property for each key of a map of any value.
func propertiesSchema(value reflect.Value, seen map[reflect.Type]bool) (JSON, bool) {
	properties := JSON{}
	keys := value.MapKeys()
	ok := true

	for i := 0; i < len(keys) && ok; i++ {
		ok = addProperty(properties, fmt.Sprint(keys[i].Interface()), value.MapIndex(keys[i]), seen)
	}

	return JSON{"type": "object", "properties": properties}, ok
}

// addProperty sets the schema of a value as a property, and tells whether JSON can hold it.
func addProperty(properties JSON, name string, value reflect.Value, seen map[reflect.Type]bool) bool {
	schema, ok := valueSchema(value, seen)
	properties[name] = schema

	return ok
}

// structSchema is an object with a property for each field encoding/json writes, required unless it is omitted
// when empty; the fields of an embedded struct without a json name are its own, as encoding/json flattens them.
// It is false for a kind that is not a struct.
func structSchema(value reflect.Value, seen map[reflect.Type]bool) (JSON, bool) {
	if value.Kind() != reflect.Struct {
		return nil, false
	}

	seen[value.Type()] = true
	defer delete(seen, value.Type())

	object := objectSchema{properties: JSON{}}
	ok := object.addFields(value, seen)

	return object.schema(), ok
}

// objectSchema gathers the properties of a struct and those that are always present.
type objectSchema struct {
	properties JSON
	required   []string
}

// schema is the object with its properties, and those that are required.
func (o *objectSchema) schema() JSON {
	schema := JSON{"type": "object", "properties": o.properties}

	if len(o.required) > 0 {
		schema["required"] = o.required
	}

	return schema
}

// addFields adds the fields of a struct, and stops at the first that JSON cannot hold.
func (o *objectSchema) addFields(value reflect.Value, seen map[reflect.Type]bool) bool {
	ok := true

	for i := 0; i < value.NumField() && ok; i++ {
		ok = o.addField(value.Type().Field(i), value.Field(i), seen)
	}

	return ok
}

// addField adds a field, the fields of an embedded struct, or nothing for a field that JSON skips.
func (o *objectSchema) addField(field reflect.StructField, value reflect.Value, seen map[reflect.Type]bool) bool {
	if isEmbedded(field, value) {
		return o.addFields(value, seen)
	}

	name := jsonconv.Name(field)
	if name == "" {
		return true
	}

	o.required = append(o.required, requiredName(field, name)...)

	return addProperty(o.properties, name, value, seen)
}

// isEmbedded tells whether JSON flattens the field: an embedded struct without a json name.
func isEmbedded(field reflect.StructField, value reflect.Value) bool {
	return field.Anonymous && field.Tag.Get("json") == "" && value.Kind() == reflect.Struct
}

// requiredName is the name of a field that JSON always writes, none for a field omitted when empty.
func requiredName(field reflect.StructField, name string) []string {
	if _, options, _ := strings.Cut(field.Tag.Get("json"), ","); strings.Contains(options, "omit") {
		return nil
	}

	return []string{name}
}
