package validation_test

import (
	"mime/multipart"
	"reflect"
	"testing"

	"github.com/orbelhq/go-framework/internal/validation"
)

func TestRulesOfReadsTheTypesAndTheTags(t *testing.T) {
	type params struct {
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

	want := ruleset(map[string]string{
		"email": "string,required,email,unique=users", "name": "string,max=80", "rank": "integer",
		"price": "numeric,min=0.5", "active": "boolean", "tags": "array", "status": "string,oneof=draft live",
		"avatar": "image", "file": "file", "Note": "string",
	})

	if got := validation.RulesOf(params{hidden: ""}); !reflect.DeepEqual(got, want) {
		t.Errorf("RulesOf = %v, want %v", got, want)
	}
}

func TestRulesOfStopsOnAMistake(t *testing.T) {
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

	for name, input := range map[string]any{
		"a map": map[string]any{}, "an unknown rule": unknownRule{}, "a channel": channel{},
		"a kind that is not the type": wrongKind{}, "an image that is text": imageText{},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("RulesOf(%T) did not panic", input)
				}
			}()

			validation.RulesOf(input)
		})
	}
}

func TestAMapIsAnObjectAndASliceAnArray(t *testing.T) {
	type params struct {
		Labels map[string]string `json:"labels"`
		Tags   []string          `json:"tags"`
	}

	rules := validation.RulesOf(params{})
	tests := []struct {
		name  string
		input map[string]any
		want  validation.Errors
	}{
		{"both right", map[string]any{"labels": map[string]any{"a": "b"}, "tags": []any{"a"}}, validation.Errors{}},
		{"both swapped", map[string]any{"labels": []any{"a"}, "tags": map[string]any{"a": "b"}}, validation.Errors{
			"labels": {"The labels field must be an object."}, "tags": {"The tags field must be an array."},
		}},
	}

	for _, test := range tests {
		_, errs, _ := validation.Validator{}.Validate(t.Context(), test.input, rules, 0)

		if !reflect.DeepEqual(errs, test.want) {
			t.Errorf("%s: errors %v, want %v", test.name, errs, test.want)
		}
	}

	if labels, _ := rules.Field("labels"); labels.Schema()["type"] != "object" {
		t.Errorf("the schema of a map = %v, want an object", labels.Schema())
	}
}

func TestTheSchemaOfAFieldFollowsItsRules(t *testing.T) {
	tests := []struct {
		tag  string
		want map[string]any
	}{
		{"string,email,max=80", map[string]any{"type": "string", "format": "email", "maxLength": 80.0}},
		{"integer,nullable,min=1", map[string]any{"type": []string{"integer", "null"}, "minimum": 1.0}},
		{"array,min=1,max=3", map[string]any{"type": "array", "minItems": 1.0, "maxItems": 3.0}},
		{"string,oneof=a b", map[string]any{"type": "string", "enum": []string{"a", "b"}}},
		{"image,max=512", map[string]any{"type": "string", "format": "binary", "description": "At most 512 KB"}},
		{"file", map[string]any{"type": "string", "format": "binary"}},
		{"boolean,min=1", map[string]any{"type": "boolean"}},
		{"datetime", map[string]any{"format": "date-time"}},
	}

	for _, test := range tests {
		if got := validation.Parse("field", test.tag).Schema(); !reflect.DeepEqual(got, test.want) {
			t.Errorf("Schema of %q = %v, want %v", test.tag, got, test.want)
		}
	}
}

func TestFromSchemaReadsATypeAndAFormat(t *testing.T) {
	tests := []struct {
		schemaType, format string
		kind               validation.Kind
		want               validation.Format
	}{
		{"number", "", validation.Number, validation.NoFormat},
		{"string", "date-time", validation.String, validation.DateTime},
		{"object", "", validation.Object, validation.NoFormat},
		{"string", "binary", validation.String, validation.NoFormat},
		{"tuple", "", validation.String, validation.NoFormat},
	}

	for _, test := range tests {
		if kind, format := validation.FromSchema(test.schemaType, test.format); kind != test.kind || format != test.want {
			t.Errorf("FromSchema(%q, %q) = %v, %v", test.schemaType, test.format, kind, format)
		}
	}
}
