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

	for name, input := range map[string]any{
		"a map": map[string]any{}, "an unknown rule": unknownRule{}, "a channel": channel{},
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
