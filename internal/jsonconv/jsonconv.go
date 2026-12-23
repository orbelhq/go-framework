// Package jsonconv turns a value into another through their JSON: a row into a model, a field of an input whose
// type decodes itself; and names a field as encoding/json does.
package jsonconv

import (
	"cmp"
	"encoding/json"
	"reflect"
	"strings"
)

// Convert fills to, a pointer, from the JSON of from, as json.Unmarshal does.
func Convert(from, to any) error {
	content, err := json.Marshal(from)
	if err != nil {
		return err
	}

	return json.Unmarshal(content, to)
}

// Name is the name of the field in JSON, as encoding/json reads it; "" for a field it skips.
func Name(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	if !field.IsExported() || name == "-" {
		return ""
	}

	return cmp.Or(name, field.Name)
}
