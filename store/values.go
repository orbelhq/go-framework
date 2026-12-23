package store

import (
	"database/sql"
	"database/sql/driver"
	"encoding"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"time"
)

// toSQL is the value of a field as a column holds it: a number, a text, a boolean and a date as they are, a type that
// writes itself as text by this text, and a list, a map or a struct as its JSON.
func toSQL(field reflect.Value) (any, error) {
	field = pointed(field)

	if isNil(field) {
		return nil, nil
	}

	if isPlain(field.Type()) && !reflect.PointerTo(field.Type()).Implements(textMarshaler) {
		return plain(field), nil
	}

	// A pointer to the value has the methods of its type and those of its pointer.
	pointer := reflect.New(field.Type())
	pointer.Elem().Set(field)

	return encoded(pointer.Interface())
}

// pointed is what a pointer or a nullable.Value holds, or the field itself; a nil pointer stays one.
func pointed(field reflect.Value) reflect.Value {
	if sent, ok := reflect.TypeAssert[interface{ Pointer() any }](field); ok {
		field = reflect.ValueOf(sent.Pointer())
	}

	for field.Kind() == reflect.Pointer && !field.IsNil() {
		field = field.Elem()
	}

	return field
}

func isNil(field reflect.Value) bool {
	switch field.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Map:
		return field.IsNil()
	}

	return false
}

// encoded is the value, given by a pointer, of a type that a driver does not take as it is.
func encoded(pointer any) (any, error) {
	switch value := pointer.(type) {
	case driver.Valuer:
		return value.Value()
	case *time.Time:
		return value.UTC(), nil
	case *[]byte:
		return *value, nil
	case encoding.TextMarshaler:
		text, err := value.MarshalText()

		return string(text), err
	}

	content, err := json.Marshal(pointer)

	return string(content), err
}

// isPlain tells whether a column holds the type as it is: a boolean, a number or a text.
func isPlain(kind reflect.Type) bool {
	return kind.Kind() >= reflect.Bool && kind.Kind() <= reflect.Float64 || kind.Kind() == reflect.String
}

// plain is a value that a driver takes; it refuses a uint64 beyond the largest int64, given by its digits.
func plain(field reflect.Value) any {
	if field.CanUint() && field.Uint() > math.MaxInt64 {
		return strconv.FormatUint(field.Uint(), 10)
	}

	return field.Interface()
}

var (
	scanner         = reflect.TypeFor[sql.Scanner]()
	textMarshaler   = reflect.TypeFor[encoding.TextMarshaler]()
	textUnmarshaler = reflect.TypeFor[encoding.TextUnmarshaler]()
	timeType        = reflect.TypeFor[time.Time]()
	bytesType       = reflect.TypeFor[[]byte]()
)

// target is where a column is read into a field: the field itself when database/sql converts it, or a decoder of its
// text or of its JSON.
func target(field reflect.Value) any {
	kind := field.Type()
	if kind.Kind() == reflect.Pointer {
		kind = kind.Elem()
	}

	pointer := reflect.PointerTo(kind)

	switch {
	case kind == timeType, kind == bytesType, pointer.Implements(scanner):
		return field.Addr().Interface()
	case isPlain(kind) && !pointer.Implements(textUnmarshaler):
		return field.Addr().Interface()
	}

	return &decoder{field: field, kind: kind}
}

// decoder reads a column into a field that database/sql does not convert.
type decoder struct {
	field reflect.Value
	kind  reflect.Type
}

// Scan fills the field from the text of the column; NULL leaves it empty.
func (d *decoder) Scan(source any) error {
	if source == nil {
		d.field.SetZero()

		return nil
	}

	decoded := reflect.New(d.kind)
	if err := decode(textOf(source), decoded.Interface()); err != nil {
		return err
	}

	if d.field.Kind() == reflect.Pointer {
		d.field.Set(decoded)
	} else {
		d.field.Set(decoded.Elem())
	}

	return nil
}

// decode fills a value from its text, or from its JSON.
func decode(text []byte, into any) error {
	if value, ok := into.(encoding.TextUnmarshaler); ok {
		return value.UnmarshalText(text)
	}

	return json.Unmarshal(text, into)
}

// textOf is the text of a column.
func textOf(source any) []byte {
	if text, ok := source.([]byte); ok {
		return text
	}

	return fmt.Append(nil, source)
}
