// Package jsonconv turns a value into another through their JSON: a row into a model, a field of an input whose
// type decodes itself.
package jsonconv

import "encoding/json"

// Convert fills to, a pointer, from the JSON of from, as json.Unmarshal does.
func Convert(from, to any) error {
	content, err := json.Marshal(from)
	if err != nil {
		return err
	}

	return json.Unmarshal(content, to)
}
