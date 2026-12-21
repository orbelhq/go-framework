package store

import (
	"cmp"
	"context"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/internal/noun"
)

var camelBoundary = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// NotFoundError is the error of a model that does not exist: "User 7 does not exist". The API answers it with 404.
type NotFoundError struct {
	Model string
	ID    int
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("%s %d does not exist", e.Model, e.ID)
}

// Table keeps one model in the table named after it: User in storage/data/users.json. The model is a struct with
// json tags in snake_case and an int ID tagged "id". The values of Create, Update and Paginate are structs too,
// read through their json tags: a field tagged omitempty is left out when it is empty, a nil pointer when it is nil.
type Table[T any] struct {
	table rowTable
	name  string
	kinds map[string]reflect.Kind
}

// NewTable returns the store of the model: store.NewTable[User](storage).
func NewTable[T any](storage *Storage) *Table[T] {
	name := reflect.TypeFor[T]().Name()
	table := noun.Plural(strings.ToLower(camelBoundary.ReplaceAllString(name, "${1}_${2}")))

	return &Table[T]{table: storage.open(table), name: name, kinds: kinds(reflect.TypeFor[T]())}
}

// kinds gives the kind of each field of the model by its json name, a pointer read as the value it points to.
func kinds(model reflect.Type) map[string]reflect.Kind {
	fields := map[string]reflect.Kind{}

	for field := range model.Fields() {
		addKind(fields, field)
	}

	return fields
}

func addKind(fields map[string]reflect.Kind, field reflect.StructField) {
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")

	if !field.IsExported() || name == "-" {
		return
	}

	fields[cmp.Or(name, field.Name)] = valueKind(field.Type)
}

// valueKind is the kind of the type, or of the type it points to.
func valueKind(field reflect.Type) reflect.Kind {
	if field.Kind() == reflect.Pointer {
		return field.Elem().Kind()
	}

	return field.Kind()
}

// Paginate returns one page of the models equal to every field of the filter, a struct read through its json tags,
// in the order of SortBy: users.Paginate(ctx, r.Page(), Filter{Name: "Ada"}, store.SortBy("-id")). A field of the
// filter or of SortBy that the model does not have is an error, whatever the storage. It counts the models, then
// reads the page.
func (s *Table[T]) Paginate(ctx context.Context, page PageRequest, filter any, options ...Option) (Page[T], error) {
	q, err := s.query(filter, options)

	if err != nil {
		return Page[T]{}, err
	}

	total, err := s.table.Count(ctx, q.where)

	if err != nil {
		return Page[T]{}, err
	}

	models, err := s.selectModels(ctx, q, window{limit: page.Size, offset: page.Offset()})

	return Page[T]{Entries: models, Total: total, Request: page}, err
}

// query is the query of the filter and the options, checked against the fields of the model.
func (s *Table[T]) query(filter any, options []Option) (query, error) {
	where, err := rowOf(filter)

	if err != nil {
		return query{}, err
	}

	q := query{where: where}

	for _, option := range options {
		option(&q)
	}

	return q, s.check(q)
}

// selectModels reads the models of the query that the window holds; none when one of them fails.
func (s *Table[T]) selectModels(ctx context.Context, q query, part window) ([]T, error) {
	rows, err := s.table.Select(ctx, q, part)

	if err != nil {
		return nil, err
	}

	models, err := s.hydrateAll(rows)

	if err != nil {
		return nil, err
	}

	return models, nil
}

// hydrateAll fills a model from each row, and stops at the first row that does not fit the model.
func (s *Table[T]) hydrateAll(rows []record) ([]T, error) {
	models := make([]T, len(rows))

	var err error

	for i := 0; i < len(rows) && err == nil; i++ {
		models[i], err = s.hydrate(rows[i])
	}

	return models, err
}

// Find returns the model, or a *NotFoundError when it does not exist.
func (s *Table[T]) Find(ctx context.Context, id int) (T, error) {
	row, err := s.table.Find(ctx, id)

	if err != nil {
		return *new(T), err
	}

	return s.found(id, row)
}

// FindMany returns the models of the ids that exist, by id, in one read of the table: the authors of a page of
// books without a query per book.
func (s *Table[T]) FindMany(ctx context.Context, ids []int) (map[int]T, error) {
	rows, err := s.table.FindMany(ctx, slices.Compact(slices.Sorted(slices.Values(ids))))

	if err != nil {
		return nil, err
	}

	models, err := s.hydrateAll(rows)

	if err != nil {
		return nil, err
	}

	return byID(rows, models), nil
}

// byID indexes each model by the id of its row.
func byID[T any](rows []record, models []T) map[int]T {
	indexed := make(map[int]T, len(rows))

	for i, row := range rows {
		id, _ := row["id"].(int)
		indexed[id] = models[i]
	}

	return indexed
}

// First returns the first model equal to every field of the filter, in the order of SortBy, and whether there is
// one: the user of an email, to sign in. It reads one row and counts nothing.
func (s *Table[T]) First(ctx context.Context, filter any, options ...Option) (T, bool, error) {
	q, err := s.query(filter, options)

	if err != nil {
		return *new(T), false, err
	}

	models, err := s.selectModels(ctx, q, window{limit: 1})

	if len(models) == 0 {
		return *new(T), false, err
	}

	return models[0], true, nil
}

// Create stores a model from the values, such as the CreateParams of a route, and returns it with its id.
func (s *Table[T]) Create(ctx context.Context, values any) (T, error) {
	row, err := rowOf(values)
	if err != nil {
		return *new(T), err
	}

	row, err = s.table.Insert(ctx, row)
	if err != nil {
		return *new(T), err
	}

	return s.hydrate(row)
}

// Update changes the fields of the values, such as the UpdateParams of a route, and returns the model, or a
// *NotFoundError when it does not exist.
func (s *Table[T]) Update(ctx context.Context, id int, values any) (T, error) {
	row, err := rowOf(values)
	if err != nil {
		return *new(T), err
	}

	row, err = s.table.Update(ctx, id, row)
	if err != nil {
		return *new(T), err
	}

	return s.found(id, row)
}

// Delete removes the model, or returns a *NotFoundError when it does not exist.
func (s *Table[T]) Delete(ctx context.Context, id int) error {
	deleted, err := s.table.Delete(ctx, id)
	if err != nil {
		return err
	}

	if !deleted {
		return s.notFound(id)
	}

	return nil
}

// found returns the model of the row, or a *NotFoundError when there is no row.
func (s *Table[T]) found(id int, row record) (T, error) {
	if row == nil {
		return *new(T), s.notFound(id)
	}

	return s.hydrate(row)
}

func (s *Table[T]) notFound(id int) error {
	return &NotFoundError{Model: s.name, ID: id}
}
