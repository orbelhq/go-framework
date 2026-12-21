package orbel

import (
	"encoding/json"
	"errors"
	"mime/multipart"
	"reflect"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/nullable"
)

type label string

// assignment is a value to set and the field it gives.
type assignment struct {
	name  string
	value any
	want  any
}

func TestAValidatedScalarIsSetToItsFieldByReflection(t *testing.T) {
	file := &multipart.FileHeader{Filename: "a.png"}

	assigns(t, []assignment{
		{"int", json.Number("12"), 12},
		{"int from a form", 12, int8(12)},
		{"int from a float", 2.0, 2},
		{"float32", json.Number("1.5"), float32(1.5)},
		{"float64", 1.5, 1.5},
		{"float from an int", 3, 3.0},
		{"text of a named type", "news", label("news")},
		{"boolean", true, true},
		{"file", file, file},
		{"pointer", json.Number("3"), new(3)},
	})
}

func TestAValidatedArrayOrObjectIsSetToItsFieldByReflection(t *testing.T) {
	assigns(t, []assignment{
		{"slice", []any{json.Number("1"), json.Number("2")}, []int{1, 2}},
		{"interface", []any{json.Number("1.5"), "a"}, []any{1.5, "a"}},
		{"map", map[string]any{"a": json.Number("1")}, map[string]int{"a": 1}},
		{"map of named keys", map[string]any{"a": "b"}, map[label]label{"a": "b"}},
		{"map of int keys", map[string]any{"1": "a"}, map[int]string{1: "a"}},
		{"type that decodes itself", "2026-12-21T20:00:00Z", time.Date(2026, 12, 21, 20, 0, 0, 0, time.UTC)},
		{"null", nil, []string(nil)},
		{"nullable null", nil, nullable.Value[int]{Set: true}},
		{"nullable value", json.Number("3"), nullable.Value[int]{Value: new(3), Set: true}},
	})
}

func assigns(t *testing.T, tests []assignment) {
	t.Helper()

	for _, test := range tests {
		test.assigned(t)
	}
}

// assigned fails the test unless assign sets the value to a field of the type of want, equal to want.
func (test assignment) assigned(t *testing.T) {
	t.Helper()

	target := reflect.New(reflect.TypeOf(test.want)).Elem()
	if err := assign(target, test.value); err != nil || !reflect.DeepEqual(target.Interface(), test.want) {
		t.Errorf("%s: assign(%#v) = %#v, %v, want %#v", test.name, test.value, target.Interface(), err, test.want)
	}
}

func TestAValueThatDoesNotFitItsFieldIsATypeMismatch(t *testing.T) {
	for _, test := range []misfit{
		{"int8 overflow", json.Number("300"), int8(0)},
		{"fraction for an int", json.Number("1.5"), 0},
		{"too large for a float", json.Number("1e999"), 0.0},
		{"array in an array of text", []any{[]any{"a"}}, []string{}},
		{"object in an array of text", []any{map[string]any{"a": "b"}}, []string{}},
		{"number in a map of text", map[string]any{"a": json.Number("1")}, map[string]string{}},
		{"text for a boolean", "true", false},
	} {
		test.mismatched(t)
	}
}

// misfit is a value that does not fit a field of the type of target.
type misfit struct {
	name   string
	value  any
	target any
}

// mismatched fails the test unless assign reports a type mismatch.
func (test misfit) mismatched(t *testing.T) {
	t.Helper()

	target := reflect.New(reflect.TypeOf(test.target)).Elem()
	if _, mismatch := errors.AsType[*json.UnmarshalTypeError](assign(target, test.value)); !mismatch {
		t.Errorf("%s: assign(%#v) is no type mismatch", test.name, test.value)
	}
}

func TestABinderSkipsTheFieldsThatJSONLeavesOut(t *testing.T) {
	type form struct {
		Name   string `json:"name"`
		Secret string `json:"-"`
	}

	binder := newBinder(reflect.TypeFor[form]())

	if !reflect.DeepEqual(binder.fields, []boundField{{index: 0, name: "name"}}) {
		t.Errorf("fields = %+v, want only name", binder.fields)
	}
}
