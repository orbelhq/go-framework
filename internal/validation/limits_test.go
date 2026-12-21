package validation_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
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

func TestANumberIsFinite(t *testing.T) {
	rules := ruleset(map[string]string{"weight": "numeric"})
	tests := []struct {
		name  string
		value any
		valid bool
	}{
		{"int", 1, true}, {"float", 1.5, true}, {"NaN", math.NaN(), false}, {"infinity", math.Inf(1), false},
		{"text", "1", false},
	}

	for _, test := range tests {
		_, errs, _ := validation.Validator{}.Validate(t.Context(), map[string]any{"weight": test.value}, rules, 0)

		if valid := len(errs) == 0; valid != test.valid {
			t.Errorf("%s: errors %v, want valid %v", test.name, errs, test.valid)
		}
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
	valid, errors, _ := validation.Validator{}.Validate(t.Context(), input, rules, 0)

	// 2^53 + 1 is past the integers a float64 holds: it is read exactly.
	if valid["age"] != 36 || valid["big"] != 9007199254740993 || valid["score"] != 9.5 {
		t.Errorf("valid = %#v, want age and big as an int, score as a float64", valid)
	}

	for _, field := range []string{"whole", "half", "name", "huge"} {
		if len(errors[field]) != 1 {
			t.Errorf("errors = %v, want %s refused", errors, field)
		}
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
	for _, size := range []int{100, 2048} {
		file, _ := upload(t, png(size))
		_, errors, _ := validation.Validator{}.Validate(t.Context(), map[string]any{"photo": file},
			ruleset(map[string]string{"photo": "image"}), 0)

		if len(errors) > 0 {
			t.Errorf("a PNG of %d bytes: errors = %v", size, errors)
		}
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
