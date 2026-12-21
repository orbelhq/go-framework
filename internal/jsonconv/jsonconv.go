// Package jsonconv turns a value into another through their JSON: a row into a model, the valid input into the
// input struct of a route.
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
