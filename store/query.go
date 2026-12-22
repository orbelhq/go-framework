package store

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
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
// breaks ties, in both directions. The models are sorted by id without it. The rows without a value come before the
// others, after them for descending; on PostgreSQL it is the reverse, the order that its indexes serve.
func SortBy(field string) Option {
	return func(q *query) { q.sort = field }
}

// check refuses a filter or a sort on a field that the model does not have.
func (s *Table[T]) check(q query) error {
	fields := slices.Collect(maps.Keys(q.where))

	if i := slices.IndexFunc(fields, s.lacks); i >= 0 {
		return fmt.Errorf("store: %s has no field %q to filter by", s.name, fields[i])
	}

	if field := cmp.Or(strings.TrimPrefix(q.sort, "-"), "id"); s.lacks(field) {
		return fmt.Errorf("store: %s has no field %q to sort by", s.name, field)
	}

	return nil
}

// lacks tells whether the model has no field of that json name; every model has an id.
func (s *Table[T]) lacks(field string) bool {
	_, ok := s.kinds[field]

	return !ok && field != "id"
}
