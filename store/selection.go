package store

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Option changes how Paginate and First read the models.
type Option func(s *selection)

// SortBy sorts the models by a field of the model, by its json name: "name", or "-name" for descending. The id
// breaks ties. The models are sorted by id without it. The rows without a value come before the others, after them for
// descending; on PostgreSQL it is the reverse, the order that its indexes serve.
func SortBy(field string) Option {
	return func(s *selection) { s.sort = field }
}

// selection is which rows are read, and in which order: those equal to every value of where, a nil one being NULL.
type selection struct {
	where *row
	sort  string
}

// UnknownSortError is a sort by a field that the model does not have. A client chooses the sort, by ?sort=, so it is
// the fault of the request, which the API answers with 422, not of the code, which a 500 would report.
type UnknownSortError struct {
	// Model is the name of the model that has no such field.
	Model string
	// Field is the field the sort asked for, without its leading "-".
	Field string
}

func (e *UnknownSortError) Error() string {
	return fmt.Sprintf("store: %s has no field %q to sort by", e.Model, e.Field)
}

// selectionOf reads a filter and the options, and refuses a field that the model does not have: a filter column is the
// fault of the code, an unknown sort field the fault of the request.
func (m model) selectionOf(filter any, options []Option) (selection, error) {
	where, err := rowOf(filter)
	if err != nil {
		return selection{}, err
	}

	chosen := selection{where: where, sort: "id"}
	for _, option := range options {
		option(&chosen)
	}

	if err := m.refuseUnknown(where.columns); err != nil {
		return selection{}, err
	}

	if !slices.Contains(m.names(), chosen.sortColumn()) {
		return selection{}, &UnknownSortError{Model: m.name, Field: strings.TrimPrefix(chosen.sort, "-")}
	}

	return chosen, nil
}

// sortColumn is the column that the selection sorts by.
func (s selection) sortColumn() string {
	return cmp.Or(strings.TrimPrefix(s.sort, "-"), "id")
}

// refuseUnknown refuses a name that is not a column of the model.
func (m model) refuseUnknown(names []string) error {
	for _, name := range names {
		if !slices.Contains(m.names(), name) {
			return fmt.Errorf("store: %s has no field %q", m.name, name)
		}
	}

	return nil
}
