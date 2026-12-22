package jsonconv_test

import (
	"math"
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
