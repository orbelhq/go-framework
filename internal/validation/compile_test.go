package validation_test

import (
	"encoding/json"
	"fmt"
	"mime/multipart"
	"strings"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/v3/nullable"
)

// portrait is the form of an image and of a file.
type portrait struct {
	Photo *multipart.FileHeader `json:"photo" validate:"image,max=1"`
	Notes *multipart.FileHeader `json:"notes"`
}

// article holds a field of each type.
type article struct {
	Email  string                `json:"email" validate:"lowercase,email,required"`
	Status string                `json:"status" validate:"oneof=draft live, max=5"`
	Price  *float64              `json:"price" validate:"min=0.5"`
	Rank   nullable.Value[int]   `json:"rank" validate:"min=1"`
	Tags   []string              `json:"tags"`
	Labels map[string]bool       `json:"labels"`
	Due    time.Time             `json:"due"`
	Photo  *multipart.FileHeader `json:"photo" validate:"image"`
	File   *multipart.FileHeader `json:"file"`
	Raw    json.RawMessage       `json:"raw"`
	Bytes  []byte                `json:"bytes"`
	Level  slug                  `json:"level"`
	Note   string                `validate:"url"`
	Skip   string                `json:"-"`
	hidden string
}

func TestEachTypeOfFieldHasItsSchema(t *testing.T) {
	type schema = map[string]any

	equal(t, rulesOf(t, article{hidden: ""}).Schema(), schema{
		"type": "object", "required": []string{"email"}, "properties": schema{
			"email":  schema{"type": "string", "format": "email"},
			"status": schema{"type": "string", "enum": []string{"draft", "live"}, "maxLength": 5.0},
			"price":  schema{"type": "number", "minimum": 0.5},
			"rank":   schema{"type": []string{"integer", "null"}, "minimum": 1.0},
			"tags":   schema{"type": "array", "items": schema{"type": "string"}},
			"labels": schema{"type": "object", "additionalProperties": schema{"type": "boolean"}},
			"due":    schema{"type": "string", "format": "date-time"},
			"photo":  schema{"type": "string", "format": "binary"},
			"file":   schema{"type": "string", "format": "binary"},
			"raw":    schema{},
			"bytes":  schema{"type": "string"},
			"level":  schema{"type": "string"},
			"Note":   schema{"type": "string", "format": "uri"},
		},
	})
}

// slug is a text that reads itself from JSON.
type slug string

func (s *slug) UnmarshalJSON(content []byte) error {
	*s = slug(strings.Trim(string(content), `"`))

	return nil
}

// comment holds itself, which no list of rules can describe.
type comment struct {
	Replies []comment `json:"replies"`
}

// mistakes are inputs that cannot be compiled, by their error.
var mistakes = map[string]any{
	`Name: the rule "requird" is unknown`: struct {
		Name string `validate:"requird"`
	}{},
	`Name: the rule "max" takes a number, such as max=80`: struct {
		Name string `validate:"max"`
	}{},
	`Name: the rule "min=NaN" takes a number, such as max=80`: struct {
		Name string `validate:"min=NaN"`
	}{},
	`Name: the rule "oneof=" needs its values, such as oneof=draft published`: struct {
		Name string `validate:"oneof="`
	}{},
	`Name: the rule "required=yes" takes no argument`: struct {
		Name string `validate:"required=yes"`
	}{},
	`Count: the rule "email" needs a string`: struct {
		Count int `validate:"email"`
	}{},
	`Photo: the rule "image" needs a *multipart.FileHeader`: struct {
		Photo string `validate:"image"`
	}{},
	`Events: an input cannot hold a chan int`:                                     struct{ Events chan int }{},
	`Counts: an input cannot hold a map[int]string`:                               struct{ Counts map[int]string }{},
	`Replies: validation_test.comment holds itself: read it as a json.RawMessage`: comment{},
}

func TestAMistakeInAnInputIsAnError(t *testing.T) {
	for want, input := range mistakes {
		if _, err := compiled(input); !strings.HasSuffix(fmt.Sprint(err), want) {
			t.Errorf("error = %v, want %s", err, want)
		}
	}
}

// shipment holds structs, lists and files.
type shipment struct {
	Email  string              `json:"email" validate:"required,email,max=80"`
	Rank   nullable.Value[int] `json:"rank" validate:"min=1"`
	Status string              `json:"status" validate:"oneof=a b"`
	Admin  bool                `json:"admin"`
	Extra  any                 `json:"extra"`
	Lines  []line              `json:"lines" validate:"min=1,max=3"`
	Prices map[string]float64  `json:"prices"`
	portrait
}

// shipmentSchema is the JSON Schema of a shipment.
var shipmentSchema = map[string]any{
	"type": "object", "required": []string{"email"},
	"properties": map[string]any{
		"email":  map[string]any{"type": "string", "format": "email", "maxLength": 80.0},
		"rank":   map[string]any{"type": []string{"integer", "null"}, "minimum": 1.0},
		"status": map[string]any{"type": "string", "enum": []string{"a", "b"}},
		"admin":  map[string]any{"type": "boolean"},
		"extra":  map[string]any{},
		"prices": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "number"}},
		"photo":  map[string]any{"type": "string", "format": "binary", "description": "At most 1 KB"},
		"notes":  map[string]any{"type": "string", "format": "binary"},
		"lines": map[string]any{"type": "array", "minItems": 1.0, "maxItems": 3.0, "items": map[string]any{
			"type": "object", "required": []string{"sku"}, "properties": map[string]any{
				"sku":      map[string]any{"type": "string", "maxLength": 8.0},
				"quantity": map[string]any{"type": "integer", "minimum": 1.0},
			},
		}},
	},
}

func TestTheSchemaOfAnInputFollowsItsRules(t *testing.T) {
	equal(t, rulesOf(t, shipment{}).Schema(), shipmentSchema)
}

func TestARuleIsFoundByItsName(t *testing.T) {
	rules := rulesOf(t, portrait{})
	_, isKnown := rules.Field("photo")
	_, isUnknown := rules.Field("video")

	equal(t, []bool{isKnown, isUnknown, rules.TakesFiles()}, []bool{true, false, true})
}
