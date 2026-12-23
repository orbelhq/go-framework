package store

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// column is a field of a struct that a table keeps, under the name of its json tag, or of its query tag for a filter.
type column struct {
	name    string
	index   []int
	options []string
	// fromQuery is a field read from the query of the URL: a zero one was not sent.
	fromQuery bool
	unique    bool
}

// columnsOf are the columns of a struct, in the order of its fields. A field of the path is not one, nor a field tagged
// json:"-"; an exported field without a tag is an error, since its column would be a guess.
func columnsOf(kind reflect.Type) ([]column, error) {
	var columns []column

	for _, field := range slices.DeleteFunc(reflect.VisibleFields(kind), isNotStored) {
		name, options, fromQuery := tagOf(field)
		if name == "" {
			return nil, fmt.Errorf("store: %s.%s needs a json tag, such as `json:\"name\"`, or `json:\"-\"`", kind,
				field.Name)
		}

		columns = append(columns, column{name, field.Index, options, fromQuery, field.Tag.Get("store") == "unique"})
	}

	return columns, nil
}

// isNotStored tells whether a table leaves the field out. The fields of an embedded struct are listed beside it.
func isNotStored(field reflect.StructField) bool {
	return !field.IsExported() || field.Anonymous || field.Tag.Get("path") != "" || field.Tag.Get("json") == "-"
}

// tagOf is the name and the options of the json tag of a field, or of its query tag.
func tagOf(field reflect.StructField) (string, []string, bool) {
	tag, fromQuery := field.Tag.Lookup("query")
	if !fromQuery {
		tag = field.Tag.Get("json")
	}

	parts := strings.Split(tag, ",")

	return parts[0], parts[1:], fromQuery
}

// omits tells whether the field was not sent: a zero value of the query, or an empty one tagged omitempty or omitzero.
func (c column) omits(value reflect.Value) bool {
	if c.fromQuery || slices.Contains(c.options, "omitzero") {
		return value.IsZero()
	}

	return slices.Contains(c.options, "omitempty") && isEmpty(value)
}

// isEmpty tells whether encoding/json leaves the value out with omitempty: false, 0, nil, or no element.
func isEmpty(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return value.Len() == 0
	}

	return value.IsZero() && value.Kind() != reflect.Struct
}

// row is what a write or a filter gives: a value for each of some columns.
type row struct {
	// id is the one that the values give, nil without one.
	id      any
	columns []string
	values  []any
}

func (r *row) add(name string, value any) {
	r.columns = append(r.columns, name)
	r.values = append(r.values, value)
}

// valueOf is the value of a column, and whether the row gives one.
func (r *row) valueOf(name string) (any, bool) {
	i := slices.Index(r.columns, name)
	if i < 0 {
		return nil, false
	}

	return r.values[i], true
}

// rowOf reads the fields that a struct sends, its id apart; nil sends nothing.
func rowOf(values any) (*row, error) {
	given := reflect.Indirect(reflect.ValueOf(values))
	if !given.IsValid() {
		return &row{}, nil
	}

	if given.Kind() != reflect.Struct {
		return nil, fmt.Errorf("store: %T is not a struct with json tags", values)
	}

	columns, err := columnsOf(given.Type())
	if err != nil {
		return nil, err
	}

	return sent(given, columns)
}

// sent is the row of the columns that a struct sends, its id apart.
func sent(given reflect.Value, columns []column) (*row, error) {
	read, err := fill(given, slices.DeleteFunc(columns, func(column column) bool {
		return column.omits(given.FieldByIndex(column.index))
	}))
	if err == nil {
		read.takeID()
	}

	return read, err
}

// takeID moves the id out of the columns.
func (r *row) takeID() {
	if i := slices.Index(r.columns, "id"); i >= 0 {
		r.id = r.values[i]
		r.columns, r.values = slices.Delete(r.columns, i, i+1), slices.Delete(r.values, i, i+1)
	}
}

// hasID tells whether the values give an id that is not empty.
func (r *row) hasID() bool {
	return r.id != nil && !reflect.ValueOf(r.id).IsZero()
}

// fill is the row of the columns of a struct.
func fill(from reflect.Value, columns []column) (*row, error) {
	filled := &row{}

	for _, column := range columns {
		value, err := toSQL(from.FieldByIndex(column.index))
		if err != nil {
			return nil, fmt.Errorf("store: the field %s: %w", column.name, err)
		}

		filled.add(column.name, value)
	}

	return filled, nil
}

// changedSince keeps the columns whose value is not the one of an earlier row of the same columns.
func (r *row) changedSince(before *row) *row {
	changed := &row{}

	for i, name := range r.columns {
		if !reflect.DeepEqual(r.values[i], before.values[i]) {
			changed.add(name, r.values[i])
		}
	}

	return changed
}
