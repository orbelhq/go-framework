package validation_test

import (
	"maps"
	"mime/multipart"
	"reflect"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/internal/validation"
)

// taggedParams holds a field of each type that RulesOf reads.
type taggedParams struct {
	Email   string                `json:"email" validate:"required,email,unique=users"`
	Name    *string               `json:"name,omitempty" validate:"max=80"`
	Rank    int                   `json:"rank"`
	Price   float64               `json:"price" validate:"min=0.5"`
	Active  bool                  `json:"active"`
	Tags    []string              `json:"tags"`
	Status  string                `json:"status" validate:"oneof=draft live"`
	Avatar  *multipart.FileHeader `json:"avatar" validate:"image"`
	File    *multipart.FileHeader `json:"file"`
	Note    string
	Ignored string `json:"-"`
	hidden  string
}

func TestRulesOfReadsTheTypesAndTheTags(t *testing.T) {
	want := ruleset(map[string]string{
		"email": "string,required,email,unique=users", "name": "string,max=80", "rank": "integer",
		"price": "numeric,min=0.5", "active": "boolean", "tags": "array", "status": "string,oneof=draft live",
		"avatar": "image", "file": "file", "Note": "string",
	})
	want[len(want)-1].Elements = validation.String

	if got := validation.RulesOf(taggedParams{hidden: ""}); !reflect.DeepEqual(got, want) {
		t.Errorf("RulesOf = %v, want %v", got, want)
	}
}

type unknownRule struct {
	Name string `json:"name" validate:"requird"`
}

type channel struct {
	Events chan int `json:"events"`
}

type wrongKind struct {
	Count string `json:"count" validate:"integer"`
}

type imageText struct {
	Avatar string `json:"avatar" validate:"image"`
}

type orderLine struct {
	SKU string `json:"sku" validate:"required"`
}

type nestedList struct {
	Lines []orderLine `json:"lines"`
}

type nestedMap struct {
	Lines map[string][]*orderLine `json:"lines"`
}

func TestRulesOfStopsOnAMistake(t *testing.T) {
	inputs := map[string]any{
		"rules in a list": nestedList{}, "rules in a map": nestedMap{},
		"a map": map[string]any{}, "an unknown rule": unknownRule{}, "a channel": channel{},
		"a kind that is not the type": wrongKind{}, "an image that is text": imageText{},
	}

	calm := slices.DeleteFunc(slices.Sorted(maps.Keys(inputs)), func(name string) bool {
		return panics(func() { validation.RulesOf(inputs[name]) })
	})

	if len(calm) > 0 {
		t.Errorf("RulesOf did not panic on %q", calm)
	}
}

// labelsAndTags holds a map and a slice.
type labelsAndTags struct {
	Labels map[string]string `json:"labels"`
	Tags   []string          `json:"tags"`
}

func TestAMapIsAnObjectAndASliceAnArray(t *testing.T) {
	rules := validation.RulesOf(labelsAndTags{})
	right, swapped := map[string]any{"labels": map[string]any{"a": "b"}, "tags": []any{"a"}},
		map[string]any{"labels": []any{"a"}, "tags": map[string]any{"a": "b"}}

	_, rightErrors, _ := validation.Validator{}.Validate(t.Context(), right, rules, 0)
	_, swappedErrors, _ := validation.Validator{}.Validate(t.Context(), swapped, rules, 0)
	labels, _ := rules.Field("labels")

	got, want := []any{rightErrors, swappedErrors, labels.Schema()["type"]}, []any{validation.Errors{}, validation.Errors{
		"labels": {"The labels field must be an object."}, "tags": {"The tags field must be an array."},
	}, "object"}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("errors right, errors swapped, schema type of the map = %v, want %v", got, want)
	}
}

func TestTheSchemaOfAFieldFollowsItsRules(t *testing.T) {
	want := map[string]map[string]any{
		"string,email,max=80":    {"type": "string", "format": "email", "maxLength": 80.0},
		"integer,nullable,min=1": {"type": []string{"integer", "null"}, "minimum": 1.0},
		"array,min=1,max=3":      {"type": "array", "minItems": 1.0, "maxItems": 3.0, "items": map[string]any{}},
		"string,oneof=a b":       {"type": "string", "enum": []string{"a", "b"}},
		"image,max=512":          {"type": "string", "format": "binary", "description": "At most 512 KB"},
		"file":                   {"type": "string", "format": "binary"},
		"boolean,min=1":          {"type": "boolean"},
		"datetime":               {"format": "date-time"},
	}
	got := map[string]map[string]any{}

	for tag := range want {
		got[tag] = validation.Parse("field", tag).Schema()
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("schemas = %v, want %v", got, want)
	}
}

func TestFromSchemaReadsATypeAndAFormat(t *testing.T) {
	tests := []struct {
		schemaType, format string
		kind               validation.Kind
		want               validation.Format
	}{
		{"number", "", validation.Number, validation.NoFormat}, {"tuple", "", validation.String, validation.NoFormat},
		{"string", "date-time", validation.String, validation.DateTime},
		{"object", "", validation.Object, validation.NoFormat}, {"string", "binary", validation.String, validation.NoFormat},
	}
	got, want := make([]any, len(tests)), make([]any, len(tests))

	for i, test := range tests {
		kind, format := validation.FromSchema(test.schemaType, test.format)
		got[i], want[i] = []any{kind, format}, []any{test.kind, test.want}
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("FromSchema = %v, want %v", got, want)
	}
}
