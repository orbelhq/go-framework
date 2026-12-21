package validation

import "strconv"

// schemaTypes and schemaFormats are the JSON Schema type of each kind and format of each format: the one place
// where the rules of a field meet JSON Schema, read by the OpenAPI document, the MCP tools and make api.
var (
	schemaTypes = map[Kind]string{
		String: "string", Integer: "integer", Number: "number", Boolean: "boolean", Array: "array",
		Object: "object", File: "string", Image: "string",
	}
	schemaFormats = map[Format]string{Email: "email", URL: "uri", Date: "date", DateTime: "date-time", UUID: "uuid"}
	// boundKeys are the keywords of min and max for each JSON Schema type.
	boundKeys = map[string][2]string{
		"string": {"minLength", "maxLength"}, "array": {"minItems", "maxItems"}, "object": {"minProperties",
			"maxProperties"}, "integer": {"minimum", "maximum"}, "number": {"minimum", "maximum"},
	}
)

// Schema is the JSON Schema of the field: its type, null when it is nullable, its format, enum and bounds. The size
// of a file is told in its description.
func (f Field) Schema() map[string]any {
	kind := schemaTypes[f.Kind]
	schema := map[string]any{}

	// A field of no kind takes any value: its schema has no type.
	switch {
	case kind == "":
	case f.Nullable:
		schema["type"] = []string{kind, "null"}
	default:
		schema["type"] = kind
	}

	if format, ok := schemaFormats[f.Format]; ok {
		schema["format"] = format
	}

	if f.Kind == File || f.Kind == Image {
		schema["format"] = "binary"
	}

	if len(f.OneOf) > 0 {
		schema["enum"] = f.OneOf
	}

	f.addBounds(schema, kind)

	return schema
}

func (f Field) addBounds(schema map[string]any, kind string) {
	if f.Kind == File || f.Kind == Image {
		if f.Max != nil {
			schema["description"] = "At most " + strconv.FormatFloat(*f.Max, 'f', -1, 64) + " KB"
		}

		return
	}

	keys, ok := boundKeys[kind]

	if !ok {
		return
	}

	if f.Min != nil {
		schema[keys[0]] = *f.Min
	}

	if f.Max != nil {
		schema[keys[1]] = *f.Max
	}
}

// FromSchema is the kind and the format of a JSON Schema type and format: "number" gives Number, "string" with
// "date-time" gives String and DateTime. An unknown type is a string; an unknown format is none.
func FromSchema(schemaType, schemaFormat string) (Kind, Format) {
	kind, ok := lookup(schemaTypes, schemaType)

	if !ok || kind == Image || kind == File {
		kind = String
	}

	format, _ := lookup(schemaFormats, schemaFormat)

	return kind, format
}
