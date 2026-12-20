package data

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"
)

var wordStart = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// NotFoundError is the error of a model that does not exist: "User 7 does not exist". The API answers it with 404.
type NotFoundError struct {
	Model string
	ID    int
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("%s %d does not exist", e.Model, e.ID)
}

// Store keeps one model in the table named after it: User in storage/data/users.json. The model is a struct with
// json tags in snake_case and an int ID tagged "id". The values of Create, Update and Paginate are structs too,
// read through their json tags: a field tagged omitempty is left out when it is empty, a nil pointer when it is nil.
type Store[T any] struct {
	table Table
	name  string
}

// NewStore returns the store of the model: data.NewStore[User](storage).
func NewStore[T any](storage *Storage) *Store[T] {
	name := reflect.TypeFor[T]().Name()
	table := strings.ToLower(wordStart.ReplaceAllString(name, "${1}_${2}")) + "s"

	return &Store[T]{table: storage.Table(table), name: name}
}

// Paginate returns one page of the models equal to every field of the filter, sorted by its "sort" field: "name",
// or "-name" for descending.
func (s *Store[T]) Paginate(ctx context.Context, page Page, filter any) (Paginated[T], error) {
	query, err := rowOf(filter)

	if err != nil {
		return Paginated[T]{}, err
	}

	rows, err := s.table.Paginate(ctx, page, query)

	if err != nil {
		return Paginated[T]{}, err
	}

	models := Paginated[T]{Items: make([]T, len(rows.Items)), Total: rows.Total, Page: page}

	for i, row := range rows.Items {
		if models.Items[i], err = hydrate[T](row); err != nil {
			return Paginated[T]{}, err
		}
	}

	return models, nil
}

// Get returns the model, or a *NotFoundError when it does not exist.
func (s *Store[T]) Get(ctx context.Context, id int) (T, error) {
	row, err := s.table.Find(ctx, id)

	return s.model(id, row, err)
}

// Create stores a model from the values, such as the CreateParams of a route, and returns it with its id.
func (s *Store[T]) Create(ctx context.Context, values any) (T, error) {
	row, err := rowOf(values)

	if err == nil {
		row, err = s.table.Insert(ctx, row)
	}

	if err != nil {
		var zero T

		return zero, err
	}

	return hydrate[T](row)
}

// Update changes the fields of the values, such as the UpdateParams of a route, and returns the model, or a
// *NotFoundError when it does not exist.
func (s *Store[T]) Update(ctx context.Context, id int, values any) (T, error) {
	row, err := rowOf(values)

	if err == nil {
		row, err = s.table.Update(ctx, id, row)
	}

	return s.model(id, row, err)
}

// Delete removes the model, or returns a *NotFoundError when it does not exist.
func (s *Store[T]) Delete(ctx context.Context, id int) error {
	deleted, err := s.table.Delete(ctx, id)

	if err == nil && !deleted {
		return s.notFound(id)
	}

	return err
}

func (s *Store[T]) model(id int, row Row, err error) (T, error) {
	if err == nil && row == nil {
		err = s.notFound(id)
	}

	if err != nil {
		var zero T

		return zero, err
	}

	return hydrate[T](row)
}

func (s *Store[T]) notFound(id int) error {
	return &NotFoundError{Model: s.name, ID: id}
}

// hydrate fills the model from a row through its json tags.
func hydrate[T any](row Row) (T, error) {
	var model T

	content, err := json.Marshal(row)

	if err == nil {
		err = json.Unmarshal(content, &model)
	}

	if err != nil {
		return model, fmt.Errorf("a row does not fit %T: %w", model, err)
	}

	return model, nil
}

// rowOf reads the values of a struct through its json tags; nil gives an empty row.
func rowOf(values any) (Row, error) {
	row := Row{}

	if values == nil {
		return row, nil
	}

	content, err := json.Marshal(values)

	if err == nil {
		decoder := json.NewDecoder(bytes.NewReader(content))
		decoder.UseNumber()
		err = decoder.Decode(&row)
	}

	if err != nil {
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
