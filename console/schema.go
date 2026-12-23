package console

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
)

// schema is the JSON Schema of a field, reduced to what its code follows.
type schema struct {
	// kind is string, integer, number, boolean or array, and element the kind of the elements of an array.
	kind, element string
	// format is email, uri, uuid, date, date-time or none.
	format string
	// values are the only ones that the field takes, none when it takes any.
	values []any
	// least and most bound the length of a text, the value of a number or the count of an array.
	least, most *float64
	isNullable  bool
}

var (
	kinds   = []string{"string", "integer", "number", "boolean", "array"}
	formats = []string{"email", "uri", "uuid", "date", "date-time"}
	// enumText is a text of an enum that a validate tag can carry: a word, never code.
	enumText = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	// descriptions are the keywords that describe a value without a rule.
	descriptions = []string{
		"title", "description", "default", "example", "examples", "deprecated", "readOnly", "writeOnly", "$comment",
		"nullable",
	}
)

// keywordReaders read the keywords that the code of a field follows, once its kind is known. Each tells whether the
// code can follow the value.
var keywordReaders = map[string]func(s *schema, value any) bool{
	"type":      func(s *schema, _ any) bool { return slices.Contains(kinds, s.kind) },
	"format":    (*schema).readFormat,
	"enum":      (*schema).readValues,
	"items":     (*schema).readElement,
	"minLength": func(s *schema, value any) bool { return s.isText() && readLimit(&s.least, value) },
	"maxLength": func(s *schema, value any) bool { return s.isText() && readLimit(&s.most, value) },
	"minimum":   func(s *schema, value any) bool { return s.isNumber() && readLimit(&s.least, value) },
	"maximum":   func(s *schema, value any) bool { return s.isNumber() && readLimit(&s.most, value) },
	"minItems":  func(s *schema, value any) bool { return s.kind == "array" && readLimit(&s.least, value) },
	"maxItems":  func(s *schema, value any) bool { return s.kind == "array" && readLimit(&s.most, value) },
}

// readSchema reads the schema of a field, its references followed. It refuses the first keyword, in the order of the
// alphabet, that the code would not follow: a rule is never left out in silence.
func readSchema(keywords map[string]any) (schema, error) {
	keywords = withoutChoice(keywords)
	kind, isNullable := kindOf(keywords["type"])
	read := schema{kind: kind, isNullable: isNullable || keywords["nullable"] == true}

	if kind == "" {
		return schema{}, fmt.Errorf("the type %s is not supported", asJSON(keywords["type"]))
	}

	for _, keyword := range slices.Sorted(maps.Keys(keywords)) {
		if !read.follow(keyword, keywords[keyword]) {
			return schema{}, fmt.Errorf("%s %s is not supported", keyword, asJSON(keywords[keyword]))
		}
	}

	return read, nil
}

// withoutChoice is the schema of anyOf: [schema, {"type": "null"}], which takes null, or the schema as it is.
func withoutChoice(keywords map[string]any) map[string]any {
	choices, _ := keywords["anyOf"].([]any)
	others := slices.DeleteFunc(slices.Clone(choices), isNullType)

	if len(choices) != 2 || len(others) != 1 {
		return keywords
	}

	merged := maps.Clone(keywords)
	delete(merged, "anyOf")
	maps.Copy(merged, member(others[0]))

	merged["nullable"] = true

	return merged
}

func isNullType(choice any) bool {
	return member(choice)["type"] == "null"
}

// member is a value as an object, nil for any other value.
func member(value any) map[string]any {
	object, _ := value.(map[string]any)

	return object
}

// kindOf is the type of a schema without null, "" for none or several, and whether null is one: "string" or
// ["string", "null"].
func kindOf(written any) (string, bool) {
	all, isList := written.([]any)
	if !isList {
		all = []any{written}
	}

	others := slices.DeleteFunc(slices.Clone(all), func(kind any) bool { return kind == "null" })
	if len(others) != 1 {
		return "", false
	}

	kind, _ := others[0].(string)

	return kind, len(others) < len(all)
}

// follow reads a keyword, and tells whether the code of the field can follow it.
func (s *schema) follow(keyword string, value any) bool {
	if read, ok := keywordReaders[keyword]; ok {
		return read(s, value)
	}

	return slices.Contains(descriptions, keyword) || strings.HasPrefix(keyword, "x-")
}

func (s *schema) readFormat(value any) bool {
	s.format, _ = value.(string)

	return s.kind == "string" && slices.Contains(formats, s.format)
}

// readValues reads an enum; null among its values makes the field nullable.
func (s *schema) readValues(value any) bool {
	all, _ := value.([]any)
	s.values = slices.DeleteFunc(slices.Clone(all), func(value any) bool { return value == nil })
	s.isNullable = s.isNullable || len(s.values) < len(all)

	return len(s.values) > 0 && !slices.ContainsFunc(s.values, func(value any) bool { return !s.lists(value) })
}

// lists tells whether an enum of the kind can hold the value.
func (s *schema) lists(value any) bool {
	if number, ok := value.(float64); ok {
		return s.kind == "number" || s.kind == "integer" && number == math.Trunc(number)
	}

	text, _ := value.(string)

	return s.isText() && enumText.MatchString(text)
}

// readElement reads items, whose type alone is followed.
func (s *schema) readElement(value any) bool {
	rules := maps.Clone(member(value))
	maps.DeleteFunc(rules, func(keyword string, _ any) bool { return keyword == "type" || keyword == "description" })
	s.element, _ = member(value)["type"].(string)

	return s.kind == "array" && len(rules) == 0 && s.element != "array" && slices.Contains(kinds, s.element)
}

// refuseEmpty gives a required text a least length, unless its schema refuses the empty text already or takes null: a
// change then refuses what a creation does.
func (s *schema) refuseEmpty() {
	if s.takesAnyText() && !s.isNullable && (s.least == nil || *s.least == 0) {
		least := 1.0
		s.least = &least
	}
}

func (s *schema) takesAnyText() bool {
	return s.kind == "string" && s.format == "" && len(s.values) == 0
}

// isText tells whether the field holds a text other than a date with its time, which Go reads as a time.Time.
func (s *schema) isText() bool {
	return s.kind == "string" && s.format != "date-time"
}

func (s *schema) isNumber() bool {
	return s.kind == "integer" || s.kind == "number"
}

func readLimit(limit **float64, value any) bool {
	number, ok := value.(float64)
	*limit = &number

	return ok
}

// asJSON is a value of a document, as the document writes it.
func asJSON(value any) string {
	content, _ := json.Marshal(value)

	return string(content)
}
