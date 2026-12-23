package validation

import (
	"math"
	"regexp"
	"strconv"
)

// A number in a text is written as in JSON: 1e3, but neither 01, +1 nor 0x10.
var (
	integerPattern = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)
	numberPattern  = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)
)

// casts read the text of a query string, a path or a form as the kind of its field, and tell whether they could.
var casts = map[Kind]func(text string) (any, bool){Integer: castInteger, Number: castNumber, Boolean: castBoolean}

// Cast turns the texts of a query string or a form into the kinds of their fields: ?user_id=3 gives 3, ?active=true
// gives true, ?ids=1&ids=2 gives [1 2]. A text that its field refuses stays text, for the validation to say so. A
// field that is not an array and is sent twice keeps its last value; an empty one that is not text is not sent.
func (r Rules) Cast(sent map[string][]string) map[string]any {
	input := map[string]any{}

	for _, field := range r {
		if texts := field.filled(sent[field.Name]); texts != nil {
			input[field.Name] = field.cast(texts)
		}
	}

	return input
}

// filled are the texts that say something for the field: nil when it was not sent. ?tags= is an empty array, and an
// empty text says something for a string alone.
func (f Field) filled(texts []string) []string {
	filled := WithoutEmpty(texts)

	if len(texts) > 0 && len(filled) == 0 {
		return map[Kind][]string{Array: {}, String: {""}}[f.Kind]
	}

	return filled
}

// WithoutEmpty are the texts that are not empty, nil when none is.
func WithoutEmpty(texts []string) []string {
	var filled []string

	for _, text := range texts {
		if text != "" {
			filled = append(filled, text)
		}
	}

	return filled
}

// cast is the value of the texts sent for the field: the last one, or each of them for an array.
func (f Field) cast(texts []string) any {
	if f.Kind != Array {
		return castText(f.Kind, texts[len(texts)-1])
	}

	elements := make([]any, len(texts))
	for i, text := range texts {
		elements[i] = castText(f.Element.Kind, text)
	}

	return elements
}

// castText is the text as the kind, the text itself when it is not of that kind.
func castText(kind Kind, text string) any {
	if cast, known := casts[kind]; known {
		if value, ok := cast(text); ok {
			return value
		}
	}

	return text
}

// castInteger reads an integer that an int holds.
func castInteger(text string) (any, bool) {
	number, err := strconv.Atoi(text)

	return number, err == nil && integerPattern.MatchString(text)
}

// castNumber reads a number that a float holds.
func castNumber(text string) (any, bool) {
	number, err := strconv.ParseFloat(text, 64)

	return number, err == nil && numberPattern.MatchString(text)
}

// castBoolean reads true or false.
func castBoolean(text string) (any, bool) {
	return text == "true", text == "true" || text == "false"
}

// isFinite tells whether a float is neither NaN nor infinite.
func isFinite(number float64) bool {
	return !math.IsNaN(number) && !math.IsInf(number, 0)
}
