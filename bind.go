package orbel

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/orbelhq/go-framework/internal/jsonconv"
	"github.com/orbelhq/go-framework/internal/validation"
)

var unmarshalerType = reflect.TypeFor[json.Unmarshaler]()

// binder fills the input struct of a route with its validated fields, by reflection. Its plan, the index and JSON
// name of each field, is read once, when the route declares its input.
type binder struct {
	input  reflect.Type
	fields []boundField
}

type boundField struct {
	index int
	name  string
}

func newBinder(input reflect.Type) *binder {
	b := &binder{input: input}

	for i := range input.NumField() {
		if name := validation.JSONName(input.Field(i)); name != "" {
			b.fields = append(b.fields, boundField{index: i, name: name})
		}
	}

	return b
}

// bind is a new value of the input struct holding the validated fields. A value that passed the rules but does not
// fit the Go type of its field, such as ["a", 1] for a []string, answers 422 on that field.
func (b *binder) bind(valid map[string]any) (any, error) {
	target := reflect.New(b.input).Elem()

	for _, field := range b.fields {
		value, ok := valid[field.name]
		if !ok {
			continue
		}

		err := assign(target.Field(field.index), value)
		if _, mismatch := errors.AsType[*json.UnmarshalTypeError](err); mismatch {
			return nil, invalidInput(validation.Errors{field.name: {
				fmt.Sprintf("The %s field holds a value of the wrong type.", field.name),
			}})
		}

		if err != nil {
			return nil, fmt.Errorf("the input does not fit %s: %w", b.input, err)
		}
	}

	return target.Interface(), nil
}

// assign sets a field to a validated value: text, a number, a boolean, a file, an array, an object, or null. A type
// that decodes itself, an interface, or a value of another shape, such as a struct, is filled as encoding/json
// fills it.
func assign(target reflect.Value, value any) error {
	if _, isNullable := validation.NullableOf(target.Type()); isNullable {
		target.Field(1).SetBool(true)

		return assign(target.Field(0), value)
	}

	if target.Kind() == reflect.Interface || reflect.PointerTo(target.Type()).Implements(unmarshalerType) {
		return jsonconv.Convert(value, target.Addr().Interface())
	}

	return assignValue(target, value)
}

// assignValue sets null, an array, an object or a scalar, through a pointer if the field is one.
func assignValue(target reflect.Value, value any) error {
	switch typed := value.(type) {
	case nil:
		target.SetZero()

		return nil
	case []any:
		return assignSlice(target, typed)
	case map[string]any:
		return assignMap(target, typed)
	}

	if target.Kind() == reflect.Pointer && reflect.TypeOf(value) != target.Type() {
		pointer := reflect.New(target.Type().Elem())
		target.Set(pointer)

		return assign(pointer.Elem(), value)
	}

	if assignScalar(target, value) {
		return nil
	}

	return jsonconv.Convert(value, target.Addr().Interface())
}

// assignSlice fills a slice with the items of an array.
func assignSlice(target reflect.Value, elements []any) error {
	if target.Kind() != reflect.Slice {
		return jsonconv.Convert(elements, target.Addr().Interface())
	}

	slice := reflect.MakeSlice(target.Type(), len(elements), len(elements))

	for i, element := range elements {
		if err := assign(slice.Index(i), element); err != nil {
			return err
		}
	}

	target.Set(slice)

	return nil
}

// assignMap fills a map with text keys with the members of an object.
func assignMap(target reflect.Value, members map[string]any) error {
	if target.Kind() != reflect.Map || target.Type().Key().Kind() != reflect.String {
		return jsonconv.Convert(members, target.Addr().Interface())
	}

	object := reflect.MakeMapWithSize(target.Type(), len(members))

	for key, member := range members {
		element := reflect.New(target.Type().Elem()).Elem()

		if err := assign(element, member); err != nil {
			return err
		}

		object.SetMapIndex(reflect.ValueOf(key).Convert(target.Type().Key()), element)
	}

	target.Set(object)

	return nil
}

// assignScalar sets text, a boolean, a number or a file to a field of its kind, and tells whether it did.
func assignScalar(target reflect.Value, value any) bool {
	switch typed := value.(type) {
	case string:
		if target.Kind() == reflect.String {
			target.SetString(typed)

			return true
		}
	case bool:
		if target.Kind() == reflect.Bool {
			target.SetBool(typed)

			return true
		}
	case int, float64, json.Number:
		return assignNumber(target, value)
	}

	if source := reflect.ValueOf(value); source.Type().AssignableTo(target.Type()) {
		target.Set(source)

		return true
	}

	return false
}

// assignNumber sets a number to an integer or float field that holds it, and tells whether it did: 1.5 or 300
// for an int8 is left to encoding/json, which refuses it.
func assignNumber(target reflect.Value, value any) bool {
	switch target.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		number, ok := integer(value)
		if ok && !target.OverflowInt(number) {
			target.SetInt(number)

			return true
		}
	case reflect.Float32, reflect.Float64:
		number, ok := float(value)
		if ok && !target.OverflowFloat(number) {
			target.SetFloat(number)

			return true
		}
	}

	return false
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
