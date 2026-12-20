package data

import (
	"encoding/json"
	"reflect"
)

// Nullable is a field of UpdateParams that a PATCH may set to a value, set to null, or leave as it is. Tag it
// omitzero, so that a field the client did not send stays out of the update:
//
//	Seat data.Nullable[string] `json:"seat,omitzero"`
//
// {"seat": "A1"} sets the seat, {"seat": null} clears it, and {} keeps it. Its rule is nullable, with the rule of
// its type.
type Nullable[T any] struct {
	// Value is the value sent, nil for null.
	Value *T
	// Set tells whether the field was sent, null included.
	Set bool
}

// MarshalJSON writes the value, or null.
func (n Nullable[T]) MarshalJSON() ([]byte, error) {
	return json.Marshal(n.Value)
}

// UnmarshalJSON reads the value, or null, and marks the field as sent.
func (n *Nullable[T]) UnmarshalJSON(content []byte) error {
	n.Set = true

	return json.Unmarshal(content, &n.Value)
}

// ValueType is the type of the value, from which the validation reads the rule of the field.
func (Nullable[T]) ValueType() reflect.Type {
	return reflect.TypeFor[T]()
}
