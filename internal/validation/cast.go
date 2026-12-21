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
// ?active=true gives true. Other values stay text; a field sent twice keeps its first value.
func Cast(values map[string][]string, rules Rules) map[string]any {
	input := map[string]any{}

	for _, name := range sentNames(values) {
		field, _ := rules.Field(name)
		input[name] = field.cast(values[name][0])
	}

	return input
}

// sentNames are the names that hold at least one value.
func sentNames(values map[string][]string) []string {
	names := slices.Collect(maps.Keys(values))

	return slices.DeleteFunc(names, func(name string) bool { return len(values[name]) == 0 })
}

// cast is the text as the kind of the field, the text itself when it is not of that kind.
func (f Field) cast(value string) any {
	cast, known := casts[f.Kind]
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

// castNumber reads a number.
func castNumber(value string) (any, bool) {
	number, err := strconv.ParseFloat(value, 64)

	return number, err == nil
}

// castBoolean reads true or false.
func castBoolean(value string) (any, bool) {
	return value == "true", value == "true" || value == "false"
}
