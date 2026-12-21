package orbel

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/orbelhq/go-framework/internal/validation"
	"github.com/orbelhq/go-framework/store"
)

// Returns gives the example of the response of the route in the OpenAPI document. The schema comes from the
// output type of the handler, or from the example when the handler returns any or a *Response. A handler that
// answers a store.Page documents the items of its page, with its meta, and takes the items as example:
//
//	orbel.Get(r, "/users/{id}", user.Get).Returns(users.Response{ID: 1, Name: "Ada"})
//	orbel.Get(r, "/users", user.List).Returns([]users.Response{{ID: 1, Name: "Ada"}})
func (route *Route) Returns(example any) *Route {
	route.example = example

	return route
}

// pageParameters are the schemas of ?page= and ?per_page=.
func pageParameters() map[string]JSON {
	return map[string]JSON{
		"page":     {"type": "integer", "minimum": 1, "default": 1},
		"per_page": {"type": "integer", "minimum": 1, "maximum": store.MaxPageSize, "default": store.DefaultPageSize},
	}
}

// responseSchema is the schema of the data envelope, nil when neither the output of the handler nor an example
// tells it, or for a type that JSON cannot hold. The schema comes from the Go type of the output, else of the
// example, never from its values: a nil pointer is the nullable schema of what it points to, an empty slice still
// has its items. The example itself is given as is.
func (route *Route) responseSchema() JSON {
	value := reflect.ValueOf(route.example)

	if route.output != nil {
		value = reflect.Zero(route.output)
	}

	if !value.IsValid() {
		return nil
	}

	schema, ok := valueSchema(value, map[reflect.Type]bool{})
	if !ok {
		return nil
	}

	if route.example != nil {
		addExample(schema, route.example)
	}

	properties := JSON{"data": schema}

	if route.paginated {
		properties["meta"], _ = valueSchema(reflect.ValueOf(store.Meta{}), map[reflect.Type]bool{})
	}

	return JSON{"type": "object", "properties": properties}
}

// addExample gives the schema its example, or the first item of a list to the schema of its items.
func addExample(schema JSON, example any) {
	sample, ok := decoded(example)
	elements, _ := sample.([]any)

	switch {
	case ok && reflect.ValueOf(example).Kind() != reflect.Slice:
		schema["examples"] = []any{sample}
	case ok && len(elements) > 0:
		if elementSchema, hasElements := schema["items"].(JSON); hasElements {
			elementSchema["examples"] = []any{elements[0]}
		}
	}
}

// decoded is the example as JSON reads it back, for the examples of the schema.
func decoded(example any) (any, bool) {
	encoded, err := json.Marshal(example)
	if err != nil {
		return nil, false
	}

	var sample any

	return sample, json.Unmarshal(encoded, &sample) == nil
}

var (
	timeType      = reflect.TypeFor[time.Time]()
	marshalerType = reflect.TypeFor[json.Marshaler]()
)

// valueSchema is the JSON schema of a Go value, read from its type as encoding/json encodes it: the value only
// tells the type behind an interface, such as the values of an orbel.JSON. It is false for a type that JSON cannot
// encode, such as a func or a channel. seen stops a type that holds itself.
func valueSchema(value reflect.Value, seen map[reflect.Type]bool) (JSON, bool) {
	if !value.IsValid() {
		return JSON{"type": "null"}, true
	}

	t := value.Type()
	valueType, isNullable := validation.NullableOf(t)

	switch {
	case t == timeType:
		return JSON{"type": "string", "format": "date-time"}, true
	case isNullable:
		return nullableSchema(reflect.Zero(valueType), seen)
	case t.Kind() == reflect.Pointer:
		return nullableSchema(reflect.Zero(t.Elem()), seen)
	case t.Kind() == reflect.Interface:
		return valueSchema(value.Elem(), seen)
	case t.Implements(marshalerType) || seen[t]:
		// A type that encodes itself, or that holds itself: any value.
		return JSON{}, true
	}

	return kindSchema(value, seen)
}

// nullableSchema is the schema of the value, or null.
func nullableSchema(value reflect.Value, seen map[reflect.Type]bool) (JSON, bool) {
	schema, ok := valueSchema(value, seen)

	if kind, isText := schema["type"].(string); ok && isText {
		schema["type"] = []string{kind, "null"}
	}

	return schema, ok
}

func kindSchema(value reflect.Value, seen map[reflect.Type]bool) (JSON, bool) {
	switch value.Kind() {
	case reflect.String:
		return JSON{"type": "string"}, true
	case reflect.Bool:
		return JSON{"type": "boolean"}, true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8,
		reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return JSON{"type": "integer"}, true
	case reflect.Float32, reflect.Float64:
		return JSON{"type": "number"}, true
	case reflect.Slice, reflect.Array:
		return listSchema(value, seen)
	case reflect.Map:
		return mapSchema(value, seen)
	case reflect.Struct:
		return structSchema(value, seen)
	}

	return nil, false
}

// listSchema is an array of the schema of its items; []byte is base64 text, as encoding/json writes it.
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
	if value.Type().Elem().Kind() != reflect.Interface {
		values, ok := valueSchema(reflect.Zero(value.Type().Elem()), seen)

		return JSON{"type": "object", "additionalProperties": values}, ok
	}

	properties := JSON{}

	for key, element := range value.Seq2() {
		schema, ok := valueSchema(element, seen)
		if !ok {
			return nil, false
		}

		properties[fmt.Sprint(key.Interface())] = schema
	}

	return JSON{"type": "object", "properties": properties}, true
}

// structSchema is an object with a property for each field encoding/json writes, required unless it is omitted
// when empty; the fields of an embedded struct without a json name are its own, as encoding/json flattens them.
func structSchema(value reflect.Value, seen map[reflect.Type]bool) (JSON, bool) {
	seen[value.Type()] = true
	defer delete(seen, value.Type())

	object := objectSchema{properties: JSON{}}

	if !object.addFields(value, seen) {
		return nil, false
	}

	schema := JSON{"type": "object", "properties": object.properties}

	if len(object.required) > 0 {
		schema["required"] = object.required
	}

	return schema, true
}

// objectSchema gathers the properties of a struct and those that are always present.
type objectSchema struct {
	properties JSON
	required   []string
}

func (o *objectSchema) addFields(value reflect.Value, seen map[reflect.Type]bool) bool {
	for i := range value.NumField() {
		if !o.addField(value.Type().Field(i), value.Field(i), seen) {
			return false
		}
	}

	return true
}

func (o *objectSchema) addField(field reflect.StructField, value reflect.Value, seen map[reflect.Type]bool) bool {
	if field.Anonymous && field.Tag.Get("json") == "" && value.Kind() == reflect.Struct {
		return o.addFields(value, seen)
	}

	name := validation.JSONName(field)

	if name == "" {
		return true
	}

	schema, ok := valueSchema(value, seen)
	if !ok {
		return false
	}

	o.properties[name] = schema

	if _, options, _ := strings.Cut(field.Tag.Get("json"), ","); !strings.Contains(options, "omit") {
		o.required = append(o.required, name)
	}

	return true
}
