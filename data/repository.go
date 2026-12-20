package data

import (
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

// Repository stores one model in the table named after it: User in storage/data/users.json. The model is a
// struct with json tags in snake_case and an int ID tagged "id".
type Repository[T any] struct {
	table Table
	name  string
}

// NewRepository returns the repository of the model: data.NewRepository[User](storage).
func NewRepository[T any](storage *Storage) *Repository[T] {
	name := reflect.TypeFor[T]().Name()
	table := strings.ToLower(wordStart.ReplaceAllString(name, "${1}_${2}")) + "s"

	return &Repository[T]{table: storage.Table(table), name: name}
}

// Paginate returns one page of the models equal to every field of the query, sorted by query["sort"].
func (r *Repository[T]) Paginate(ctx context.Context, page Page, query map[string]any) (Paginated[T], error) {
	rows, err := r.table.Paginate(ctx, page, query)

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
func (r *Repository[T]) Get(ctx context.Context, id int) (T, error) {
	row, err := r.table.Find(ctx, id)

	return r.model(id, row, err)
}

// Create stores a model from the values and returns it with its id.
func (r *Repository[T]) Create(ctx context.Context, values map[string]any) (T, error) {
	row, err := r.table.Insert(ctx, values)

	if err != nil {
		var zero T

		return zero, err
	}

	return hydrate[T](row)
}

// Update changes the fields given and returns the model, or a *NotFoundError when it does not exist.
func (r *Repository[T]) Update(ctx context.Context, id int, values map[string]any) (T, error) {
	row, err := r.table.Update(ctx, id, values)

	return r.model(id, row, err)
}

// Delete removes the model, or returns a *NotFoundError when it does not exist.
func (r *Repository[T]) Delete(ctx context.Context, id int) error {
	deleted, err := r.table.Delete(ctx, id)

	if err == nil && !deleted {
		return r.notFound(id)
	}

	return err
}

func (r *Repository[T]) model(id int, row Row, err error) (T, error) {
	if err == nil && row == nil {
		err = r.notFound(id)
	}

	if err != nil {
		var zero T

		return zero, err
	}

	return hydrate[T](row)
}

func (r *Repository[T]) notFound(id int) error {
	return &NotFoundError{Model: r.name, ID: id}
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
