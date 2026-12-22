package validation

import (
	"cmp"
	"maps"
	"strconv"
)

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
	// kindsBySchemaType and formatsBySchema read a JSON Schema back: a string is never a file.
	kindsBySchemaType = map[string]Kind{
		"string": String, "integer": Integer, "number": Number, "boolean": Boolean, "array": Array, "object": Object,
	}
	formatsBySchema = inverse(schemaFormats)
)

// Schema is the JSON Schema of the field: its type, null when it is nullable, its format, enum and bounds. The size
// of a file is told in its description.
func (f Field) Schema() map[string]any {
	kind := schemaTypes[f.Kind]
	schema := map[string]any{}

	maps.Copy(schema, f.typeSchema(kind))
	maps.Copy(schema, f.formatSchema())
	maps.Copy(schema, f.enumSchema())
	maps.Copy(schema, f.boundSchema(kind))
	maps.Copy(schema, f.elementsSchema())

	return schema
}

// elementsSchema is the schema of the elements of an array, of no type when its Go type does not tell it.
func (f Field) elementsSchema() map[string]any {
	if f.Kind != Array {
		return nil
	}

	return map[string]any{"items": Field{Kind: f.Elements}.Schema()}
}

// typeSchema is the type of the field, with null when it is nullable. A field of no kind takes any value: its
// schema has no type.
func (f Field) typeSchema(kind string) map[string]any {
	if kind == "" {
		return nil
	}

	if f.Nullable {
		return map[string]any{"type": []string{kind, "null"}}
	}

	return map[string]any{"type": kind}
}

// formatSchema is the format of the field: binary for a file.
func (f Field) formatSchema() map[string]any {
	if f.isUpload() {
		return map[string]any{"format": "binary"}
	}

	format, ok := schemaFormats[f.Format]
	if !ok {
		return nil
	}

	return map[string]any{"format": format}
}

// enumSchema is the enum of oneof.
func (f Field) enumSchema() map[string]any {
	if len(f.OneOf) == 0 {
		return nil
	}

	return map[string]any{"enum": f.OneOf}
}

// boundSchema is min and max as the keywords of the type, or the size of a file in its description.
func (f Field) boundSchema(kind string) map[string]any {
	if f.isUpload() {
		return f.sizeSchema()
	}

	keys, ok := boundKeys[kind]
	if !ok {
		return nil
	}

	return f.boundKeywords(keys)
}

// boundKeywords are min and max as the keywords of a JSON Schema type: minLength and maxLength for a string.
func (f Field) boundKeywords(keys [2]string) map[string]any {
	schema := map[string]any{}
	putBound(schema, keys[0], f.Min)
	putBound(schema, keys[1], f.Max)

	return schema
}

// sizeSchema tells the largest size of a file, which JSON Schema has no keyword for.
func (f Field) sizeSchema() map[string]any {
	if f.Max == nil {
		return nil
	}

	return map[string]any{"description": "At most " + strconv.FormatFloat(*f.Max, 'f', -1, 64) + " KB"}
}

// putBound sets a keyword of the schema to the bound, when there is one.
func putBound(schema map[string]any, key string, bound *float64) {
	if bound != nil {
		schema[key] = *bound
	}
}

// FromSchema is the kind and the format of a JSON Schema type and format: "number" gives Number, "string" with
// "date-time" gives String and DateTime. An unknown type is a string; an unknown format is none.
func FromSchema(schemaType, schemaFormat string) (Kind, Format) {
	return cmp.Or(kindsBySchemaType[schemaType], String), formatsBySchema[schemaFormat]
}
