package jsonconv_test

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/internal/jsonconv"
)

func TestConvertFillsAStructFromAMap(t *testing.T) {
	var book struct {
		Title string `json:"title"`
	}

	if err := jsonconv.Convert(map[string]any{"title": "Dune"}, &book); err != nil || book.Title != "Dune" {
		t.Errorf("Convert = %v, %+v", err, book)
	}
}

func TestConvertReportsAValueThatJSONCannotHold(t *testing.T) {
	var number float64

	if err := jsonconv.Convert(math.Inf(1), &number); err == nil {
		t.Error("Convert encoded +Inf")
	}
}

func TestNameIsTheNameThatEncodingJSONGivesAField(t *testing.T) {
	fields := []reflect.StructField{
		{Name: "Title", Tag: `json:"title,omitempty"`},
		{Name: "Author"},
		{Name: "Secret", Tag: `json:"-"`},
		{Name: "hidden", PkgPath: "jsonconv_test", Tag: `json:"hidden"`},
	}
	got := make([]string, 0, len(fields))

	for _, field := range fields {
		got = append(got, jsonconv.Name(field))
	}

	if want := []string{"title", "Author", "", ""}; !slices.Equal(got, want) {
		t.Errorf("Name = %q, want %q", got, want)
	}
}
