package orbel

import (
	"encoding/json"
	"reflect"
)

// convertedKinds are the kinds whose JSON value fills a field of a named type of that kind: a string fills a
// field of type Role string.
var convertedKinds = map[reflect.Kind]bool{reflect.String: true, reflect.Bool: true}

// assignScalar sets text, a boolean, a number or a file to a field that holds it, and tells whether it did.
func assignScalar(target reflect.Value, value any) bool {
	if isNumber(value) {
		return assignNumber(target, value)
	}

	source := reflect.ValueOf(value)
	if !fits(source, target) {
		return false
	}

	target.Set(source.Convert(target.Type()))

	return true
}

// isNumber tells whether the value is a number of the input: an int, a float64 or a JSON number.
func isNumber(value any) bool {
	switch value.(type) {
	case int, float64, json.Number:
		return true
	}

	return false
}

// fits tells whether the value goes in the field as it is: text or a boolean in a field of that kind, or a value
// of a type assignable to the field, such as a file.
func fits(source, target reflect.Value) bool {
	sameKind := source.Kind() == target.Kind() && convertedKinds[source.Kind()]

	return sameKind || source.Type().AssignableTo(target.Type())
}

// assignNumber sets a number to a signed integer or a float field that holds it, and tells whether it did: 1.5 or
// 300 for an int8 is left to encoding/json, which refuses it.
func assignNumber(target reflect.Value, value any) bool {
	if target.CanInt() {
		return assignInteger(target, value)
	}

	if target.CanFloat() {
		return assignFloat(target, value)
	}

	return false
}

// assignInteger sets an integer that the field holds, and tells whether it did.
func assignInteger(target reflect.Value, value any) bool {
	number, ok := integer(value)
	ok = ok && !target.OverflowInt(number)

	if ok {
		target.SetInt(number)
	}

	return ok
}

// assignFloat sets a number that the field holds, and tells whether it did.
func assignFloat(target reflect.Value, value any) bool {
	number, ok := float(value)
	ok = ok && !target.OverflowFloat(number)

	if ok {
		target.SetFloat(number)
	}

	return ok
}

// integer reads an int, or a JSON number written as an integer.
func integer(value any) (int64, bool) {
	switch typed := value.(type) {
	case int:
		return int64(typed), true
	case json.Number:
		number, err := typed.Int64()

		return number, err == nil
	}

	return 0, false
}

// float reads a float64, or a JSON number that a float64 holds.
func float(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case json.Number:
		number, err := typed.Float64()

		return number, err == nil
	}

	return 0, false
}
