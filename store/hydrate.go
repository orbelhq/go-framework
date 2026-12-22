package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/internal/jsonconv"
)

// hydrate fills the model from a row through its json tags. A SQL column holds a boolean as 0 or 1 on SQLite and
// MySQL, a list or an object as its JSON text, and a DECIMAL or NUMERIC as its text: the kind of the field of the
// model turns them back, for a row of a JSON table too.
func (s *Table[T]) hydrate(row record) (T, error) {
	var model T

	for name, value := range row {
		row[name] = fit(s.kinds[name], value)
	}

	if err := jsonconv.Convert(row, &model); err != nil {
		return model, fmt.Errorf("a row does not fit %T: %w", model, err)
	}

	return model, nil
}

func fit(kind reflect.Kind, value any) any {
	switch value := value.(type) {
	case int:
		return fitInteger(kind, value)
	case string:
		return fitText(kind, value)
	}

	return value
}

// jsonKinds are the kinds of field that a SQL column holds as JSON text.
var jsonKinds = []reflect.Kind{reflect.Slice, reflect.Map, reflect.Struct}

// fitInteger is 0 or 1 as a boolean for a boolean field.
func fitInteger(kind reflect.Kind, value int) any {
	if kind == reflect.Bool {
		return value != 0
	}

	return value
}

// numberKinds are the kinds of field that read the text of a number, such as a DECIMAL column gives.
var numberKinds = []reflect.Kind{
	reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
	reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64,
}

// fitText is JSON text as JSON for a list, a map or a struct field, and the text of a number, such as "12.50" of
// a DECIMAL column, as that number for a number field.
func fitText(kind reflect.Kind, value string) any {
	if readsAsJSON(kind, value) {
		return json.RawMessage(value)
	}

	return value
}

// readsAsJSON tells whether the field of that kind reads the text as JSON rather than as a string.
func readsAsJSON(kind reflect.Kind, value string) bool {
	if slices.Contains(numberKinds, kind) {
		return isNumber(value)
	}

	return slices.Contains(jsonKinds, kind) && json.Valid([]byte(value))
}

// isNumber tells whether the text is a JSON number and nothing else: json.Number also decodes a quoted number,
// null and surrounding spaces, which the comparison with its text refuses.
func isNumber(value string) bool {
	var number json.Number

	return json.Unmarshal([]byte(value), &number) == nil && value == number.String()
}

// rowOf reads the values of a struct through its json tags; nil gives an empty row.
func rowOf(values any) (record, error) {
	if values == nil {
		return record{}, nil
	}

	row, err := decodeRow(values)

	if err != nil {
		return nil, fmt.Errorf("%T is not a struct with json tags: %w", values, err)
	}

	return numbers(row), nil
}

// decodeRow is the JSON object of the values, with its numbers as json.Number.
func decodeRow(values any) (record, error) {
	content, err := json.Marshal(values)

	if err != nil {
		return nil, err
	}

	row := record{}

	return row, decodeNumbers(content, &row)
}

// decodeNumbers decodes one JSON value into the target, its numbers as json.Number so that an integer beyond 2^53
// stays exact. Text after the value is an error, as for json.Unmarshal.
func decodeNumbers(content []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()

	if err := decoder.Decode(target); err != nil {
		return err
	}

	return requireEnd(decoder)
}

// requireEnd fails unless the decoder read all its input.
func requireEnd(decoder *json.Decoder) error {
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("invalid character after the JSON value")
	}

	return nil
}

// numbers turns the JSON numbers of the row into the numbers that the tables store.
func numbers(row record) record {
	for name, value := range row {
		row[name] = number(value)
	}

	return row
}

// number turns a JSON number into an int when it is whole, a float64 otherwise, the types the tables store. A whole
// number that an int cannot hold, such as a uint64 beyond the largest int or a big.Int, keeps its exact digits; so
// does a float64 of such a whole value, as the digits of its shortest form, which compare exactly with those digits.
func number(value any) any {
	text, ok := value.(json.Number)

	if !ok {
		return value
	}

	return numberOf(text)
}

// numberOf is the int, the exact digits or the float64 of the JSON number.
func numberOf(text json.Number) any {
	if whole, err := text.Int64(); err == nil {
		return int(whole)
	}

	if !strings.ContainsAny(text.String(), ".eE") {
		return text
	}

	decimal, _ := text.Float64()

	return decimal
}
