package validation

import (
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
	maps.Copy(schema, f.contentSchema())

	return schema
}

// contentSchema is the schema of what the field holds: the elements of an array, the values of a map, the fields of a
// struct.
func (f Field) contentSchema() map[string]any {
	switch {
	case f.Fields != nil:
		return f.Fields.schemas()
	case f.Element != nil:
		return map[string]any{map[Kind]string{Array: "items", Object: "additionalProperties"}[f.Kind]: f.Element.Schema()}
	}

	return nil
}

// Schema is the JSON Schema of the object that the rules describe.
func (r Rules) Schema() map[string]any {
	schema := r.schemas()
	schema["type"] = "object"

	return schema
}

// schemas are the properties of the fields, and the names of those that are required.
func (r Rules) schemas() map[string]any {
	properties := make(map[string]any, len(r))

	for _, field := range r {
		properties[field.Name] = field.Schema()
	}

	schema := map[string]any{"properties": properties}

	if required := r.required(); len(required) > 0 {
		schema["required"] = required
	}

	return schema
}

// required are the names of the required fields.
func (r Rules) required() []string {
	var names []string

	for _, field := range r {
		if field.Required {
			names = append(names, field.Name)
		}
	}

	return names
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
	if f.IsUpload() {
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
	if f.IsUpload() {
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
