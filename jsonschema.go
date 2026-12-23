package orbel

import (
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/orbelhq/go-framework/v3/internal/validation"
)

// JSON is a JSON object of any shape, such as the data of a session: orbel.JSON{"user_id": 7}.
type JSON = map[string]any

var (
	timeType          = reflect.TypeFor[time.Time]()
	marshalerType     = reflect.TypeFor[json.Marshaler]()
	textMarshalerType = reflect.TypeFor[encoding.TextMarshaler]()
	// scalarTypes are the JSON Schema types of the Go kinds that JSON writes as a scalar.
	scalarTypes = map[reflect.Kind]string{
		reflect.String: "string", reflect.Bool: "boolean", reflect.Float32: "number", reflect.Float64: "number",
		reflect.Int: "integer", reflect.Int8: "integer", reflect.Int16: "integer", reflect.Int32: "integer",
		reflect.Int64: "integer", reflect.Uint: "integer", reflect.Uint8: "integer", reflect.Uint16: "integer",
		reflect.Uint32: "integer", reflect.Uint64: "integer",
	}
)

// schemaWriter writes the JSON Schema of a Go type as encoding/json encodes it. It remembers the structs it is in, to
// stop at one that holds itself, and the first type that JSON cannot encode.
type schemaWriter struct {
	inside []reflect.Type
	err    error
}

// schemaOf is the JSON Schema of a type. The error is that of a type that JSON cannot encode, such as a func.
func schemaOf(t reflect.Type) (JSON, error) {
	writer := &schemaWriter{}

	return writer.schema(t), writer.err
}

// schema is the schema of a type: a date, what a pointer holds or null, any value for a type that encodes itself or
// that holds itself, or the schema of its kind.
func (w *schemaWriter) schema(t reflect.Type) JSON {
	if t == timeType {
		return JSON{"type": "string", "format": "date-time"}
	}

	if inner, isWrapped := wrappedType(t); isWrapped {
		return orNull(w.schema(inner))
	}

	if w.isOpaque(t) {
		return JSON{}
	}

	return w.kindSchema(t)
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

// isOpaque tells whether the type says nothing of its JSON: an interface, a type that encodes itself or one that holds
// itself.
func (w *schemaWriter) isOpaque(t reflect.Type) bool {
	return t.Kind() == reflect.Interface || t.Implements(marshalerType) || slices.Contains(w.inside, t)
}

// orNull is the schema, or null.
func orNull(schema JSON) JSON {
	if kind, isOne := schema["type"].(string); isOne {
		schema["type"] = []string{kind, "null"}
	}

	return schema
}

// kindSchema is the schema of a scalar, a list, a map or a struct.
func (w *schemaWriter) kindSchema(t reflect.Type) JSON {
	if t.Implements(textMarshalerType) {
		return JSON{"type": "string"}
	}

	if scalar, isScalar := scalarTypes[t.Kind()]; isScalar {
		return JSON{"type": scalar}
	}

	return w.compositeSchema(t)
}

// compositeSchema is the schema of a list, a map or a struct; JSON cannot encode another kind.
func (w *schemaWriter) compositeSchema(t reflect.Type) JSON {
	switch t.Kind() {
	case reflect.Slice, reflect.Array:
		return w.listSchema(t)
	case reflect.Map:
		return JSON{"type": "object", "additionalProperties": w.schema(t.Elem())}
	case reflect.Struct:
		return w.structSchema(t)
	}

	w.err = fmt.Errorf("the answer holds a %s, which JSON cannot encode", t)

	return JSON{}
}

// listSchema is an array of the schema of its elements; []byte is base64 text, as encoding/json writes it.
func (w *schemaWriter) listSchema(t reflect.Type) JSON {
	if t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8 {
		return JSON{"type": "string", "contentEncoding": "base64"}
	}

	return JSON{"type": "array", "items": w.schema(t.Elem())}
}

// structSchema is an object with a property for each field encoding/json writes, required unless it is omitted when
// empty.
func (w *schemaWriter) structSchema(t reflect.Type) JSON {
	w.inside = append(w.inside, t)
	defer func() { w.inside = w.inside[:len(w.inside)-1] }()

	properties, required := JSON{}, []string(nil)

	for _, field := range validation.Fields(t) {
		if name := validation.JSONName(field); name != "" {
			properties[name] = w.schema(field.Type)
			required = append(required, requiredName(field, name)...)
		}
	}

	schema := JSON{"type": "object", "properties": properties}
	if len(required) > 0 {
		schema["required"] = required
	}

	return schema
}

// requiredName is the name of a field that JSON always writes, none for a field omitted when empty.
func requiredName(field reflect.StructField, name string) []string {
	if _, options, _ := strings.Cut(field.Tag.Get("json"), ","); strings.Contains(options, "omit") {
		return nil
	}

	return []string{name}
}

// notWord is what the name of an operation cannot hold.
var notWord = regexp.MustCompile(`[^a-z0-9]+`)

// operationName is the name of the route in the OpenAPI document and as a tool: get_v1_users_id for GET
// /v1/users/{id:int}.
func (route *mountedRoute) operationName() string {
	name := strings.ToLower(route.Method + publicPath(route.segments))

	return strings.Trim(notWord.ReplaceAllString(name, "_"), "_")
}
