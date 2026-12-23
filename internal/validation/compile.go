package validation

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/orbelhq/go-framework/v2/nullable"
)

var (
	fileType        = reflect.TypeFor[*multipart.FileHeader]()
	bytesType       = reflect.TypeFor[[]byte]()
	timeType        = reflect.TypeFor[time.Time]()
	unmarshalerType = reflect.TypeFor[json.Unmarshaler]()
	// nullablePath is the package of nullable.Value, whose instances are named Value[T].
	nullablePath = reflect.TypeFor[nullable.Value[any]]().PkgPath()
	// kindsOfGo are the kinds of the Go kinds that an input holds.
	kindsOfGo = map[reflect.Kind]Kind{
		reflect.String: String, reflect.Bool: Boolean, reflect.Slice: Array, reflect.Map: Object, reflect.Struct: Object,
		reflect.Int: Integer, reflect.Int8: Integer, reflect.Int16: Integer, reflect.Int32: Integer, reflect.Int64: Integer,
		reflect.Float32: Number, reflect.Float64: Number,
	}
)

// compiler reads the rules of a struct. It remembers the structs it is in, to refuse one that holds itself.
type compiler struct {
	inside []reflect.Type
}

// Compile reads the rules of one field of an input, that the client names name, from its type and its validate tag:
//
//	type CreateParams struct {
//		Email string `json:"email" validate:"required,email,lowercase"`
//		Lines []Line `json:"lines" validate:"required,min=1"`
//		Due   time.Time `json:"due"`
//	}
//
// The type gives the kind: string, integer, number, boolean, array for a slice, object for a map or a struct, a date
// and time for a time.Time, a file for a *multipart.FileHeader. A nullable.Value takes null. The rules of a struct in
// the field, or in its elements, are checked too.
func Compile(field reflect.StructField, name string) (Field, error) {
	return new(compiler).field(field, name)
}

// field reads one field, and names it in its error.
func (c *compiler) field(field reflect.StructField, name string) (Field, error) {
	compiled, err := c.typed(field.Type)
	compiled.Name = name

	if err = cmp.Or(err, compiled.readTag(field.Tag.Get("validate"))); err != nil {
		return Field{}, fmt.Errorf("%s: %w", field.Name, err)
	}

	return compiled, nil
}

// typed is a field of the type, without the rules of a tag.
func (c *compiler) typed(t reflect.Type) (Field, error) {
	value, isNullable := unwrap(t)

	compiled, err := c.valued(value)
	compiled.Nullable = isNullable

	return compiled, err
}

// unwrap is the type that a nullable.Value or a pointer holds, and whether it takes null.
func unwrap(t reflect.Type) (reflect.Type, bool) {
	if value, isNullable := NullableOf(t); isNullable {
		return value, true
	}

	if t.Kind() == reflect.Pointer && t != fileType {
		return t.Elem(), false
	}

	return t, false
}

// valued is a field of a type that is neither a pointer nor nullable.
func (c *compiler) valued(t reflect.Type) (Field, error) {
	switch {
	case t == timeType:
		return Field{Kind: String, Format: DateTime}, nil
	case t == fileType:
		return Field{Kind: File}, nil
	case t == bytesType:
		return Field{Kind: String}, nil
	case readsItself(t):
		return Field{Kind: kindsOfGo[scalarOf(t)]}, nil
	}

	return c.composed(t)
}

// readsItself tells whether the type reads any value of JSON: an interface, or a type with UnmarshalJSON.
func readsItself(t reflect.Type) bool {
	return t.Kind() == reflect.Interface || reflect.PointerTo(t).Implements(unmarshalerType)
}

// scalarOf is the Go kind of a type that reads itself when JSON writes that kind as one value, Invalid otherwise: only
// the type knows how a struct or a slice of it is written.
func scalarOf(t reflect.Type) reflect.Kind {
	if slices.Contains([]reflect.Kind{reflect.Struct, reflect.Slice, reflect.Map}, t.Kind()) {
		return reflect.Invalid
	}

	return t.Kind()
}

// composed is a field of a scalar, a slice, a map or a struct.
func (c *compiler) composed(t reflect.Type) (Field, error) {
	if !isReadable(t) {
		return Field{}, fmt.Errorf("an input cannot hold a %s", t)
	}

	compiled := Field{Kind: kindsOfGo[t.Kind()]}

	var err error

	switch t.Kind() {
	case reflect.Struct:
		compiled.Fields, err = c.fields(t)
	case reflect.Slice, reflect.Map:
		compiled.Element, err = c.element(t.Elem())
	}

	return compiled, err
}

// isReadable tells whether JSON writes a value of the type: a map needs text keys.
func isReadable(t reflect.Type) bool {
	_, known := kindsOfGo[t.Kind()]

	return known && (t.Kind() != reflect.Map || t.Key().Kind() == reflect.String)
}

// element is what each value of a slice or a map is.
func (c *compiler) element(t reflect.Type) (*Field, error) {
	compiled, err := c.typed(t)

	return &compiled, err
}

// fields are the rules of the JSON fields of a struct inside the input.
func (c *compiler) fields(t reflect.Type) (Rules, error) {
	if slices.Contains(c.inside, t) {
		return nil, fmt.Errorf("%s holds itself: read it as a json.RawMessage", t)
	}

	c.inside = append(c.inside, t)
	defer func() { c.inside = c.inside[:len(c.inside)-1] }()

	rules := Rules{}

	var errs []error
	for _, field := range Fields(t) {
		errs = append(errs, c.add(&rules, field))
	}

	return rules.sorted(), errors.Join(errs...)
}

// add adds the rules of a field that JSON reads.
func (c *compiler) add(rules *Rules, field reflect.StructField) error {
	name := JSONName(field)
	if name == "" {
		return nil
	}

	compiled, err := c.field(field, name)
	*rules = append(*rules, compiled)

	return err
}

// sorted are the rules by name.
func (r Rules) sorted() Rules {
	slices.SortFunc(r, func(a, b Field) int { return strings.Compare(a.Name, b.Name) })

	return r
}

// Fields are the fields of a struct, with those of the structs it embeds in their place, as encoding/json reads them.
func Fields(t reflect.Type) []reflect.StructField {
	return slices.DeleteFunc(reflect.VisibleFields(t), func(field reflect.StructField) bool {
		return field.Anonymous && field.Type.Kind() == reflect.Struct && field.Tag == ""
	})
}

// NullableOf tells whether t is a nullable.Value[T], and gives T.
func NullableOf(t reflect.Type) (reflect.Type, bool) {
	isValue := t.Kind() == reflect.Struct && t.PkgPath() == nullablePath && strings.HasPrefix(t.Name(), "Value[")
	if !isValue {
		return nil, false
	}

	return t.Field(0).Type.Elem(), true
}

// JSONName is the name of the field in JSON, as encoding/json reads it; "" for a field it skips.
func JSONName(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	if !field.IsExported() || name == "-" {
		return ""
	}

	return cmp.Or(name, field.Name)
}
