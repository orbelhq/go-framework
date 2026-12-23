// Package validation checks the input of a route against the types and the validate tags of its struct, compiled once
// into Rules.
package validation

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Errors maps the path of each invalid field, such as email or lines.0.quantity, to its messages.
type Errors map[string][]string

// Add records what is wrong with the field at the path, as a sentence: "The name field is required."
func (e Errors) Add(path string, messages ...string) {
	for _, message := range messages {
		e[path] = append(e[path], fmt.Sprintf("The %s field %s.", path, message))
	}
}

// pass is one validation of an input: what it found wrong, and the error of an upload that cannot be read.
type pass struct {
	errs   Errors
	failed error
}

// Validate returns the declared fields only, their numbers and texts as their rules read them. Errors is empty when the
// input is valid; the error is that of an upload that cannot be read.
func (r Rules) Validate(input map[string]any) (map[string]any, Errors, error) {
	p := &pass{errs: Errors{}}
	valid := p.object(r, "", input)

	return valid, p.errs, p.failed
}

// object checks each field of an object whose path starts with the prefix, and returns those that were sent.
func (p *pass) object(rules Rules, prefix string, input map[string]any) map[string]any {
	valid := map[string]any{}

	for _, field := range rules {
		if value, sent := p.sent(field, prefix, input); sent {
			valid[field.Name] = value
		}
	}

	return valid
}

// sent is the checked value of a field, and whether the input holds it.
func (p *pass) sent(field Field, prefix string, input map[string]any) (any, bool) {
	value, isSent := input[field.Name]
	if !isSent {
		p.errs.Add(prefix+field.Name, unless(!field.Required, "is required")...)

		return nil, false
	}

	return p.value(field, prefix+field.Name, value), true
}

// value checks one value, then the values it holds, and returns it as its field reads it.
func (p *pass) value(field Field, path string, value any) any {
	if field.isUnfilled(value) {
		p.errs.Add(path, field.unfilled(value)...)

		return value
	}

	value = field.normalize(value)
	messages, err := field.messages(value)
	p.failed = cmp.Or(p.failed, err)
	p.errs.Add(path, messages...)

	return p.content(field, path, value)
}

// content is the value with the fields of its struct, or each of its elements, checked too.
func (p *pass) content(field Field, path string, value any) any {
	switch typed := value.(type) {
	case []any:
		return p.list(field, path, typed)
	case map[string]any:
		return p.members(field, path, typed)
	}

	return value
}

// list checks each element of an array, whose path ends with its index: tags.0.
func (p *pass) list(field Field, path string, elements []any) []any {
	if field.Element == nil {
		return elements
	}

	checked := make([]any, len(elements))
	for i, element := range elements {
		checked[i] = p.value(*field.Element, path+"."+strconv.Itoa(i), element)
	}

	return checked
}

// members checks the fields of a struct, or each value of a map, whose path ends with its key.
func (p *pass) members(field Field, path string, object map[string]any) map[string]any {
	if field.Fields != nil {
		return p.object(field.Fields, path+".", object)
	}

	return p.entries(field, path, object)
}

// entries checks each value of a map.
func (p *pass) entries(field Field, path string, object map[string]any) map[string]any {
	if field.Element == nil {
		return object
	}

	checked := make(map[string]any, len(object))
	for _, key := range slices.Sorted(maps.Keys(object)) {
		checked[key] = p.value(*field.Element, path+"."+key, object[key])
	}

	return checked
}

// isUnfilled tells whether the value is null, or an empty text for a required field of text. Any other empty text is a
// value, that every rule of its field checks.
func (f Field) isUnfilled(value any) bool {
	return value == nil && f.Kind != Any || value == "" && f.Kind == String && f.Required
}

// unfilled is what is wrong with a null, or with the empty text of a required field.
func (f Field) unfilled(value any) []string {
	if value == nil && f.Nullable {
		return nil
	}

	if f.Required {
		return []string{"is required"}
	}

	return []string{"must not be null"}
}

// normalize reads a number by the kind of its field, a lowercase text in lowercase, and the T and Z of a date and time
// in uppercase, which RFC 3339 takes in lowercase too. A value that its kind refuses stays as it was sent.
func (f Field) normalize(value any) any {
	switch typed := value.(type) {
	case string:
		return f.normalizeText(typed)
	case fmt.Stringer:
		return f.normalizeNumber(typed)
	}

	return value
}

// normalizeText is the text in the case that its field stores.
func (f Field) normalizeText(text string) string {
	if f.Format == DateTime {
		return strings.ToUpper(text)
	}

	if f.Lowercase && IsText(text) {
		return strings.ToLower(text)
	}

	return text
}

// normalizeNumber is a JSON number as an int or a float64, or the number itself when its field does not hold it.
func (f Field) normalizeNumber(number fmt.Stringer) any {
	read, isNumber := numberReaders[f.Kind]
	if !isNumber {
		return number
	}

	value, err := read(number.String())
	if err != nil {
		return number
	}

	return value
}

// numberReaders read a JSON number exactly as the kind of its field holds it.
var numberReaders = map[Kind]func(text string) (any, error){
	Integer: func(text string) (any, error) { return strconv.Atoi(text) },
	Number:  func(text string) (any, error) { return strconv.ParseFloat(text, 64) },
}

// parsesAs tells whether the text is a time of the layout.
func parsesAs(layout string) func(text string) bool {
	return func(text string) bool {
		_, err := time.Parse(layout, text)

		return err == nil
	}
}
