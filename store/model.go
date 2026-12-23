package store

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/v2/internal/noun"
)

// model is the struct that a table stores: its name, the name of its table and its columns.
type model struct {
	name    string
	table   string
	columns []column
}

var camelBoundary = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// ModelError is what NewTable panics with for a struct that is not a model: orbel.New returns it.
type ModelError struct {
	message string
}

func (e *ModelError) Error() string {
	return e.message
}

// modelOf reads a model, whose id is of the type of the key, or panics: a mistake of the code stops the start.
func modelOf(kind, key reflect.Type) model {
	table := noun.Plural(strings.ToLower(camelBoundary.ReplaceAllString(kind.Name(), "${1}_${2}")))

	columns, err := columnsOf(kind)
	if err != nil {
		panic(&ModelError{err.Error()})
	}

	read := model{name: kind.Name(), table: table, columns: columns}
	if err := read.check(kind, key); err != nil {
		panic(&ModelError{err.Error()})
	}

	return read
}

// check refuses a model without its id, and a name that is not one of SQL.
func (m model) check(kind, key reflect.Type) error {
	if id, _ := kind.FieldByName("ID"); id.Type != key || id.Tag.Get("json") != "id" {
		return fmt.Errorf("store: %s needs its id: ID %s `json:\"id\"`", kind, key)
	}

	i := slices.IndexFunc(m.names(), func(name string) bool { return !noun.IsSnake(name) })
	if i >= 0 {
		return fmt.Errorf("store: %q of %s is not in snake_case", m.names()[i], kind)
	}

	return nil
}

// names are the columns of the model.
func (m model) names() []string {
	names := make([]string, len(m.columns))

	for i, column := range m.columns {
		names[i] = column.name
	}

	return names
}

// stored are the columns that a write gives: all but the id.
func (m model) stored() []column {
	return slices.DeleteFunc(slices.Clone(m.columns), func(column column) bool { return column.name == "id" })
}

// uniqueNames are the columns whose value no two rows share.
func (m model) uniqueNames() []string {
	var names []string

	for _, column := range m.columns {
		if column.unique {
			names = append(names, column.name)
		}
	}

	return names
}
