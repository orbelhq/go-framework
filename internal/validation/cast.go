package validation

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// casts read the text of a query string or a form as the kind of its field, and tell whether they could.
var casts = map[Kind]func(text string) (any, bool){Integer: castInteger, Number: castNumber, Boolean: castBoolean}

// Cast turns the text values of a query string or a form into the kinds of their fields: ?user_id=3 gives 3,
// ?active=true gives true, ?ids=1&ids=2 gives [1 2] to an array of integers. Other values stay text, the elements
// of an array of unsigned integers too, as no input field holds one; a field that is not an array and is sent twice
// keeps its first value.
func Cast(values map[string][]string, rules Rules) map[string]any {
	input := map[string]any{}

	for _, name := range sentNames(values) {
		field, _ := rules.Field(name)
		input[name] = field.read(values[name])
	}

	return input
}

// read is the value of the texts sent for the field: the first one as its kind, or, for an array, each text that is
// not empty as the kind of its elements. ?tags=a&tags=b gives [a b], ?tags= the empty array.
func (f Field) read(texts []string) any {
	if f.Kind != Array {
		return castText(f.Kind, texts[0])
	}

	texts = slices.DeleteFunc(slices.Clone(texts), func(text string) bool { return text == "" })
	elements := make([]any, len(texts))

	for i, text := range texts {
		elements[i] = castText(f.Elements, text)
	}

	return elements
}

// sentNames are the names that hold at least one value.
func sentNames(values map[string][]string) []string {
	names := slices.Collect(maps.Keys(values))

	return slices.DeleteFunc(names, func(name string) bool { return len(values[name]) == 0 })
}

// castText is the text as the kind, the text itself when it is not of that kind.
func castText(kind Kind, value string) any {
	cast, known := casts[kind]
	if !known {
		return value
	}

	typed, ok := cast(value)
	if !ok {
		return value
	}

	return typed
}

// castInteger reads an integer. Atoi takes a leading +, which a JSON integer does not.
func castInteger(value string) (any, bool) {
	number, err := strconv.Atoi(value)

	return number, err == nil && !strings.HasPrefix(value, "+")
}

// castNumber reads a finite number: JSON has no NaN nor infinity.
func castNumber(value string) (any, bool) {
	number, err := strconv.ParseFloat(value, 64)

	return number, err == nil && isFinite(number)
}

// castBoolean reads true or false.
func castBoolean(value string) (any, bool) {
	return value == "true", value == "true" || value == "false"
}
