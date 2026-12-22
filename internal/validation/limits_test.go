package validation_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/internal/validation"
)

// png is the start of a PNG image, padded to size bytes.
func png(size int) []byte {
	head := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")

	return append(head, bytes.Repeat([]byte{0}, max(0, size-len(head)))...)
}

func TestMinAndMaxAcceptTheLimitItself(t *testing.T) {
	input := map[string]any{
		"name": "Ad", "tags": []any{"a", "b", "c"}, "score": json.Number("10"), "age": json.Number("18"),
	}
	rules := ruleset(
		map[string]string{"name": "min=2", "tags": "max=3", "score": "numeric,max=10", "age": "integer,min=18"},
	)

	if _, errors, _ := (validation.Validator{}).Validate(t.Context(), input, rules, 0); len(errors) > 0 {
		t.Errorf("errors at the limits = %v", errors)
	}
}

func TestMaxCountsTheEntriesOfAnObject(t *testing.T) {
	rules := ruleset(map[string]string{"labels": "object,max=1"})
	errors := fieldErrors(t, validation.Validator{}, rules, "labels", map[string]any{"a": "1", "b": "2"})

	if want := []string{"The labels field must be at most 1 entries."}; !slices.Equal(errors, want) {
		t.Errorf("errors = %q, want %q", errors, want)
	}
}

func TestANumberIsFinite(t *testing.T) {
	rules := ruleset(map[string]string{"weight": "numeric"})
	values := map[string]any{"int": 1, "float": 1.5, "NaN": math.NaN(), "infinity": math.Inf(1), "text": "1"}
	want := map[string]bool{"int": true, "float": true, "NaN": false, "infinity": false, "text": false}
	got := map[string]bool{}

	for name, value := range values {
		got[name] = fieldErrors(t, validation.Validator{}, rules, "weight", value) == nil
	}

	if !maps.Equal(got, want) {
		t.Errorf("valid = %v, want %v", got, want)
	}
}

func TestAJSONNumberIsReadByTheKindOfItsField(t *testing.T) {
	input := map[string]any{
		"age": json.Number("36"), "big": json.Number("9007199254740993"), "whole": json.Number("36.0"),
		"half": json.Number("1.5"), "name": "x", "score": json.Number("9.5"), "huge": json.Number("1e999"),
	}
	rules := ruleset(map[string]string{
		"age": "integer", "big": "integer", "whole": "integer", "half": "integer", "name": "integer",
		"score": "numeric", "huge": "numeric",
	})
	valid, errs, _ := validation.Validator{}.Validate(t.Context(), input, rules, 0)

	// 2^53 + 1 is past the integers a float64 holds: it is read exactly.
	got := []any{valid["age"], valid["big"], valid["score"], slices.Sorted(maps.Keys(errs))}
	want := []any{36, 9007199254740993, 9.5, []string{"half", "huge", "name", "whole"}}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("age, big, score, refused = %#v, want %#v", got, want)
	}
}

func TestNullableDoesNotExcuseAnEmptyText(t *testing.T) {
	_, errors, _ := validation.Validator{}.Validate(t.Context(), map[string]any{"name": ""},
		ruleset(map[string]string{"name": "required,nullable"}), 0)

	if len(errors["name"]) != 1 {
		t.Errorf("errors = %v, want the empty text required", errors)
	}
}

func TestCastKeepsTheTextThatItsRulesDoNotRead(t *testing.T) {
	values := map[string][]string{"name": {"true"}, "active": {"yes"}, "on": {"false"}, "empty": {}}
	got := validation.Cast(values, ruleset(map[string]string{"name": "string", "active": "boolean", "on": "boolean"}))
	want := map[string]any{"name": "true", "active": "yes", "on": false}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Cast = %#v, want %#v", got, want)
	}
}

func TestAnImageIsKnownByItsContent(t *testing.T) {
	rules := ruleset(map[string]string{"photo": "image"})
	got := map[int][]string{}

	for _, size := range []int{100, 2048} {
		file, _ := upload(t, png(size))
		got[size] = fieldErrors(t, validation.Validator{}, rules, "photo", file)
	}

	if want := (map[int][]string{100: nil, 2048: nil}); !reflect.DeepEqual(got, want) {
		t.Errorf("errors of PNG images by size = %v, want none", got)
	}
}

func TestRulesOfNamesWhatItGot(t *testing.T) {
	defer func() {
		if message := fmt.Sprint(recover()); !strings.Contains(message, "is a struct, not <nil>") {
			t.Errorf("RulesOf(nil) panicked with %q", message)
		}
	}()

	validation.RulesOf(nil)
}
