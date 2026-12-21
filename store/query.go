package store

import (
	"fmt"
	"strings"
)

// query selects the rows of a page: those equal to every field of where, sorted by sort, "name" or "-name" for
// descending, "id" by default.
type query struct {
	where record
	sort  string
}

// Option changes how Paginate and First read the models.
type Option func(q *query)

// SortBy sorts the models by a field of the model, by its json name: "name", or "-name" for descending. The id
// breaks ties. The models are sorted by id without it.
func SortBy(field string) Option {
	return func(q *query) { q.sort = field }
}

// check refuses a filter or a sort on a field that the model does not have.
func (s *Table[T]) check(q query) error {
	for field := range q.where {
		if _, ok := s.kinds[field]; !ok {
			return fmt.Errorf("store: %s has no field %q to filter by", s.name, field)
		}
	}

	if field := strings.TrimPrefix(q.sort, "-"); field != "" && field != "id" {
		if _, ok := s.kinds[field]; !ok {
			return fmt.Errorf("store: %s has no field %q to sort by", s.name, field)
		}
	}

	return nil
}
