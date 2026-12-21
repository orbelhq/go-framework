package orbel

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"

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
		b.fields = slices.Concat(b.fields, boundAt(input.Field(i), i))
	}

	return b
}

// boundAt is the field of the struct as the binder fills it, none when JSON leaves it out.
func boundAt(field reflect.StructField, index int) []boundField {
	name := validation.JSONName(field)
	if name == "" {
		return nil
	}

	return []boundField{{index: index, name: name}}
}

// bind is a new value of the input struct holding the validated fields, nil on a route without input. A value
// that passed the rules but does not fit the Go type of its field, such as ["a", 1] for a []string, answers 422 on
// that field.
func (b *binder) bind(valid map[string]any) (any, error) {
	if b == nil {
		return nil, nil
	}

	target := reflect.New(b.input).Elem()
	if err := b.fill(target, valid); err != nil {
		return nil, err
	}

	return target.Interface(), nil
}

// fill sets each field of the struct that the input holds, and stops at the first that does not fit.
func (b *binder) fill(target reflect.Value, valid map[string]any) error {
	var err error

	for i := 0; i < len(b.fields) && err == nil; i++ {
		err = b.fillField(target, b.fields[i], valid)
	}

	return err
}

// fillField sets one field of the struct, left as it is when the input does not hold it.
func (b *binder) fillField(target reflect.Value, field boundField, valid map[string]any) error {
	value, present := valid[field.name]
	if !present {
		return nil
	}

	return b.fieldError(field.name, assign(target.Field(field.index), value))
}

// fieldError is the 422 of a value of the wrong type for its field, and any other error wrapped; nil for nil.
func (b *binder) fieldError(name string, err error) error {
	if _, mismatch := errors.AsType[*json.UnmarshalTypeError](err); mismatch {
		message := fmt.Sprintf("The %s field holds a value of the wrong type.", name)

		return invalidInput(validation.Errors{name: {message}})
	}

	if err != nil {
		return fmt.Errorf("the input does not fit %s: %w", b.input, err)
	}

	return nil
}

// assign sets a field to a validated value: text, a number, a boolean, a file, an array, an object, or null. A type
// that decodes itself, an interface, or a value of another shape, such as a struct, is filled as encoding/json
// fills it.
func assign(target reflect.Value, value any) error {
	if _, isNullable := validation.NullableOf(target.Type()); isNullable {
		target.Field(1).SetBool(true)

		return assign(target.Field(0), value)
	}

	if decodesItself(target.Type()) {
		return jsonconv.Convert(value, target.Addr().Interface())
	}

	return assignValue(target, value)
}

// decodesItself tells whether encoding/json fills the type: an interface, or a type with UnmarshalJSON.
func decodesItself(field reflect.Type) bool {
	return field.Kind() == reflect.Interface || reflect.PointerTo(field).Implements(unmarshalerType)
}

// assignValue sets null, an array, or another value.
func assignValue(target reflect.Value, value any) error {
	if value == nil {
		target.SetZero()

		return nil
	}

	if elements, isArray := value.([]any); isArray {
		return assignSlice(target, elements)
	}

	return assignObject(target, value)
}

// assignObject sets an object, or a value that is neither null, an array nor an object.
func assignObject(target reflect.Value, value any) error {
	if members, isObject := value.(map[string]any); isObject {
		return assignMap(target, members)
	}

	return assignLeaf(target, value)
}

// assignLeaf sets text, a number, a boolean or a file, through a pointer if the field is one.
func assignLeaf(target reflect.Value, value any) error {
	if needsPointer(target, value) {
		return assignPointer(target, value)
	}

	if assignScalar(target, value) {
		return nil
	}

	return jsonconv.Convert(value, target.Addr().Interface())
}

// needsPointer tells whether the field is a pointer that the value is not.
func needsPointer(target reflect.Value, value any) bool {
	return target.Kind() == reflect.Pointer && reflect.TypeOf(value) != target.Type()
}

// assignPointer points the field to a new value set to the value.
func assignPointer(target reflect.Value, value any) error {
	pointer := reflect.New(target.Type().Elem())
	target.Set(pointer)

	return assign(pointer.Elem(), value)
}

// assignSlice fills a slice with the elements of an array.
func assignSlice(target reflect.Value, elements []any) error {
	if target.Kind() != reflect.Slice {
		return jsonconv.Convert(elements, target.Addr().Interface())
	}

	slice := reflect.MakeSlice(target.Type(), len(elements), len(elements))
	err := assignElements(slice, elements)
	target.Set(slice)

	return err
}

// assignElements sets each element of the slice, and stops at the first that does not fit.
func assignElements(slice reflect.Value, elements []any) error {
	var err error

	for i := 0; i < len(elements) && err == nil; i++ {
		err = assign(slice.Index(i), elements[i])
	}

	return err
}

// assignMap fills a map with text keys with the members of an object.
func assignMap(target reflect.Value, members map[string]any) error {
	if !isTextMap(target.Type()) {
		return jsonconv.Convert(members, target.Addr().Interface())
	}

	object := reflect.MakeMapWithSize(target.Type(), len(members))
	err := assignMembers(object, members)
	target.Set(object)

	return err
}

// isTextMap tells whether the type is a map with text keys.
func isTextMap(field reflect.Type) bool {
	return field.Kind() == reflect.Map && field.Key().Kind() == reflect.String
}

// assignMembers sets each member of the object in the map, and stops at the first that does not fit.
func assignMembers(object reflect.Value, members map[string]any) error {
	keys := slices.Collect(maps.Keys(members))

	var err error

	for i := 0; i < len(keys) && err == nil; i++ {
		err = assignMember(object, keys[i], members[keys[i]])
	}

	return err
}

// assignMember sets one member of the object in the map.
func assignMember(object reflect.Value, key string, member any) error {
	element := reflect.New(object.Type().Elem()).Elem()
	err := assign(element, member)
	object.SetMapIndex(reflect.ValueOf(key).Convert(object.Type().Key()), element)

	return err
}
