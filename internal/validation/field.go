package validation

import (
	"mime/multipart"
	"slices"
	"strings"
)

// Kind is the type of the value a field takes.
type Kind uint8

// The kinds of a field. Any takes every value: a type that reads itself from JSON checks it.
const (
	Any Kind = iota
	String
	Integer
	Number
	Boolean
	Array
	Object
	File
	Image
)

// Format is the format of a text field.
type Format uint8

// The formats of a text field.
const (
	NoFormat Format = iota
	Email
	URL
	Date
	DateTime
	UUID
)

// Field is the compiled rules of one field of an input: read once from its Go type and its validate tag, then
// checked on each request without parsing anything.
type Field struct {
	// Name is the name of the field for the client.
	Name string
	Kind Kind
	// Fields are the fields of a struct; Element is what each value of a slice or a map is.
	Fields  Rules
	Element *Field
	Format  Format
	// Required refuses a missing or empty value; Nullable takes null; Lowercase stores the text in lowercase.
	Required, Nullable, Lowercase bool
	// Min and Max bound the length of a text, the value of a number, the count of an array or of an
	// object, or the KB of a file.
	Min, Max *float64
	// OneOf lists the values the field takes, when it is set.
	OneOf []string
}

// Rules are the compiled fields of a struct, sorted by name.
type Rules []Field

// Field returns the field of that name.
func (r Rules) Field(name string) (Field, bool) {
	i, found := slices.BinarySearchFunc(r, name, func(f Field, name string) int { return strings.Compare(f.Name, name) })
	if !found {
		return Field{}, false
	}

	return r[i], true
}

// TakesFiles tells whether a field is a file or an image.
func (r Rules) TakesFiles() bool {
	return slices.ContainsFunc(r, Field.IsUpload)
}

// IsUpload tells whether the field takes a file or an image.
func (f Field) IsUpload() bool {
	return f.Kind == File || f.Kind == Image
}

// isFile tells whether the value is an upload.
func isFile(value any) bool {
	_, ok := value.(*multipart.FileHeader)

	return ok
}
