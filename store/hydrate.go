package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"

	"github.com/orbelhq/go-framework/internal/jsonconv"
)

// hydrate fills the model from a row through its json tags. A SQL column holds a boolean as 0 or 1 on SQLite and
// MySQL, and a list or an object as its JSON text: the kind of the field of the model turns them back, for a row of
// a JSON table too.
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

// fitText is JSON text as JSON for a list, a map or a struct field.
func fitText(kind reflect.Kind, value string) any {
	if slices.Contains(jsonKinds, kind) && json.Valid([]byte(value)) {
		return json.RawMessage(value)
	}

	return value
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

// number turns a JSON number into an int when it is whole, a float64 otherwise, the types the tables store.
func number(value any) any {
	text, ok := value.(json.Number)

	if !ok {
		return value
	}

	if whole, err := text.Int64(); err == nil {
		return int(whole)
	}

	decimal, _ := text.Float64()

	return decimal
}
