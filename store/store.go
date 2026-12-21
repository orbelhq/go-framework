package store

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/internal/jsonconv"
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
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")

		if !field.IsExported() || name == "-" {
			continue
		}

		kind := field.Type.Kind()

		if kind == reflect.Pointer {
			kind = field.Type.Elem().Kind()
		}

		fields[cmp.Or(name, field.Name)] = kind
	}

	return fields
}

// Paginate returns one page of the models equal to every field of the filter, a struct read through its json tags,
// in the order of SortBy: users.Paginate(ctx, r.Page(), Filter{Name: "Ada"}, store.SortBy("-id")). A field of the
// filter or of SortBy that the model does not have is an error, whatever the storage.
func (s *Table[T]) Paginate(ctx context.Context, page PageRequest, filter any, options ...Option) (Page[T], error) {
	where, err := rowOf(filter)
	if err != nil {
		return Page[T]{}, err
	}

	q := query{where: where}

	for _, option := range options {
		option(&q)
	}

	if err := s.check(q); err != nil {
		return Page[T]{}, err
	}

	rows, err := s.table.Paginate(ctx, page, q)
	if err != nil {
		return Page[T]{}, err
	}

	models := Page[T]{Entries: make([]T, len(rows.Entries)), Total: rows.Total, Request: page}

	for i, row := range rows.Entries {
		if models.Entries[i], err = s.hydrate(row); err != nil {
			return Page[T]{}, err
		}
	}

	return models, nil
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

	models := make(map[int]T, len(rows))

	for _, row := range rows {
		id, _ := row["id"].(int)

		if models[id], err = s.hydrate(row); err != nil {
			return nil, err
		}
	}

	return models, nil
}

// First returns the first model equal to every field of the filter, in the order of SortBy, and whether there is
// one: the user of an email, to sign in.
func (s *Table[T]) First(ctx context.Context, filter any, options ...Option) (T, bool, error) {
	page, err := s.Paginate(ctx, PageRequest{Number: 1, Size: 1}, filter, options...)
	if err != nil || len(page.Entries) == 0 {
		return *new(T), false, err
	}

	return page.Entries[0], true, nil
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

// hydrate fills the model from a row through its json tags. A SQL column holds a boolean as 0 or 1 on SQLite and
// MySQL, and a list or an object as its JSON text: the kind of the field of the model turns them back.
func (s *Table[T]) hydrate(row record) (T, error) {
	var model T

	for name, value := range row {
		row[name] = fit(s.kinds[name], value)
	}

	if err := jsonconv.Convert(row, &model); err != nil {
		return model, fmt.Errorf("a row does not fit %T: %w", model, err)
	}

	return model, nil
}

func fit(kind reflect.Kind, value any) any {
	switch value := value.(type) {
	case int:
		if kind == reflect.Bool {
			return value != 0
		}
	case string:
		if (kind == reflect.Slice || kind == reflect.Map || kind == reflect.Struct) && json.Valid([]byte(value)) {
			return json.RawMessage(value)
		}
	}

	return value
}

// rowOf reads the values of a struct through its json tags; nil gives an empty row.
func rowOf(values any) (record, error) {
	row := record{}

	if values == nil {
		return row, nil
	}

	content, err := json.Marshal(values)
	if err != nil {
		return nil, fmt.Errorf("%T is not a struct with json tags: %w", values, err)
	}

	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()

	if err := decoder.Decode(&row); err != nil {
		return nil, fmt.Errorf("%T is not a struct with json tags: %w", values, err)
	}

	for name, value := range row {
		row[name] = number(value)
	}

	return row, nil
}

// number turns a JSON number into an int when it is whole, a float64 otherwise, the types the tables store.
func number(value any) any {
	text, ok := value.(json.Number)

	if !ok {
		return value
	}

	if whole, err := text.Int64(); err == nil {
		return int(whole)
	}

	decimal, _ := text.Float64()

	return decimal
}
