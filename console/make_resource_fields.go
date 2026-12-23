package console

import (
	"cmp"
	"fmt"
	"regexp"
	"strings"

	"github.com/orbelhq/go-framework/internal/noun"
)

// field is one field of the model: Tag holds its validate tag without required, which Required adds on creation.
type field struct {
	Go, Type, JSON, Tag, Example string
	Required, Nullable           bool
}

// CreateType is the type of the field in CreateParams: a pointer when null is allowed.
func (f field) CreateType() string {
	if f.Nullable {
		return "*" + f.Type
	}

	return f.Type
}

// UpdateType is the type of the field in UpdateParams, where every field is optional: a pointer, or a slice, or a
// nullable.Value when null clears it.
func (f field) UpdateType() string {
	if f.Nullable {
		return "nullable.Value[" + f.Type + "]"
	}

	if strings.HasPrefix(f.Type, "[]") {
		return f.Type
	}

	return "*" + f.Type
}

// Omit is the json option that leaves a field out of UpdateParams when the client does not send it.
func (f field) Omit() string {
	if f.Nullable {
		return "omitzero"
	}

	return "omitempty"
}

// CreateTag is the validate tag of the field in CreateParams.
func (f field) CreateTag() string {
	if f.Required {
		return strings.Trim("required,"+f.Tag, ",")
	}

	return f.Tag
}

// refusesEmpty finds the rules that an empty text breaks in a validate tag.
var refusesEmpty = regexp.MustCompile(`(^|,)(min=|email|url|uuid|date|oneof=)`)

// UpdateTag is the validate tag of the field in UpdateParams: a change never empties a text that a creation requires.
func (f field) UpdateTag() string {
	if f.mayBeEmptied() {
		return strings.Trim("min=1,"+f.Tag, ",")
	}

	return f.Tag
}

func (f field) mayBeEmptied() bool {
	return f.Required && f.CreateType() == "string" && !refusesEmpty.MatchString(f.Tag)
}

// parseFields reads name:string price:float.
func parseFields(definitions []string) ([]field, error) {
	fields := make([]field, len(definitions))
	errs := make([]error, len(definitions))

	for i, definition := range definitions {
		fields[i], errs[i] = parseField(definition)
	}

	if err := cmp.Or(errs...); err != nil {
		return nil, err
	}

	return fields, nil
}

// parseField reads name:string.
func parseField(definition string) (field, error) {
	json, kind, _ := strings.Cut(definition, ":")

	types, ok := fieldTypes[kind]
	if !ok || !isFieldName(json) {
		return field{}, fmt.Errorf("%q is not a field such as name:string", definition)
	}

	return field{Go: goName(json), Type: types[0], JSON: json, Example: types[1], Required: true}, nil
}

// isFieldName tells whether the name can name a field: snake_case and not id, which every model has.
func isFieldName(name string) bool {
	return noun.IsSnake(name) && name != "id"
}

// goName turns user_id into UserID.
func goName(snake string) string {
	var name strings.Builder

	for word := range strings.SplitSeq(snake, "_") {
		name.WriteString(goWord(word))
	}

	return name.String()
}

// goWord is the word in Go: id gives ID, name gives Name.
func goWord(word string) string {
	if upper, ok := initialism[word]; ok {
		return upper
	}

	if word == "" {
		return ""
	}

	return strings.ToUpper(word[:1]) + word[1:]
}
