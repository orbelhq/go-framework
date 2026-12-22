package validation_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/internal/validation"
	"github.com/orbelhq/go-framework/nullable"
)

// listParams holds arrays of each kind of element.
type listParams struct {
	Tags    []string              `json:"tags"`
	IDs     []int                 `json:"ids"`
	Ratios  []float64             `json:"ratios"`
	Flags   *[]bool               `json:"flags"`
	Ranks   nullable.Value[[]int] `json:"ranks"`
	Content []byte                `json:"content"`
	Name    string                `json:"name"`
}

func TestAnArrayKnowsTheKindOfItsElements(t *testing.T) {
	want := map[string]validation.Kind{
		"tags": validation.String, "ids": validation.Integer, "ratios": validation.Number,
		"flags": validation.Boolean, "ranks": validation.Integer, "content": validation.Any, "name": validation.Any,
	}

	got := map[string]validation.Kind{}

	for _, field := range validation.RulesOf(listParams{}) {
		got[field.Name] = field.Elements
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("the kinds of the elements are %v, want %v", got, want)
	}
}

func TestCastReadsEachValueOfAnArray(t *testing.T) {
	rules := validation.RulesOf(listParams{})
	sent := map[string][]string{
		"tags": {"7", "", "a,b"}, "ids": {"1", "x"}, "ratios": {"0.5", "NaN", "Inf"}, "flags": {"true"},
		"ranks": {""}, "name": {"first", "second"}, "content": {"a"},
	}
	got := validation.Cast(sent, rules)
	want := map[string]any{
		"tags": []any{"7", "a,b"}, "ids": []any{1, "x"}, "ratios": []any{0.5, "NaN", "Inf"}, "flags": []any{true},
		"ranks": []any{}, "name": "first", "content": []any{"a"},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Cast = %#v, want %#v", got, want)
	}

	if !slices.Equal(sent["tags"], []string{"7", "", "a,b"}) {
		t.Errorf("Cast changed the values sent: %q", sent["tags"])
	}
}

func TestTheSchemaOfAnArrayTellsItsElements(t *testing.T) {
	want := map[string]any{"type": "array", "items": map[string]any{"type": "integer"}}

	if got := (validation.Field{Kind: validation.Array, Elements: validation.Integer}).Schema(); !reflect.DeepEqual(
		got, want) {
		t.Errorf("Schema = %v, want %v", got, want)
	}
}
