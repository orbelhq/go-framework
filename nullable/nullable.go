// Package nullable holds Value, a field that a PATCH may set to a value, set to null, or leave as it is.
package nullable

import "encoding/json"

// Value is a field of UpdateParams that a PATCH may set to a value, set to null, or leave as it is. Tag it
// omitzero, so that a field the client did not send stays out of the update:
//
//	Seat nullable.Value[string] `json:"seat,omitzero"`
//
// {"seat": "A1"} sets the seat, {"seat": null} clears it, and {} keeps it.
type Value[T any] struct {
	// Value is the value sent, nil for null.
	Value *T
	// Set tells whether the field was sent, null included.
	Set bool
}

// MarshalJSON writes the value, or null.
func (v Value[T]) MarshalJSON() ([]byte, error) {
	return json.Marshal(v.Value)
}

// UnmarshalJSON reads the value, or null, and marks the field as sent.
func (v *Value[T]) UnmarshalJSON(content []byte) error {
	v.Set = true

	return json.Unmarshal(content, &v.Value)
}

// Pointer is the value, nil for null, for the table that stores it.
func (v Value[T]) Pointer() any {
	return v.Value
}
