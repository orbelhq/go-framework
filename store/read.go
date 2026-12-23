package store

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"strings"

	"github.com/orbelhq/go-framework/v2/domain"
)

// Paginate returns one page of the models equal to every field of the filter, a struct such as the ListParams of a
// route, in the order of SortBy: users.Paginate(ctx, page, filter, store.SortBy("-id")). A field of the query of the
// URL that is empty filters nothing; nil filters nothing.
func (t *Table[T]) Paginate(ctx context.Context, page PageRequest, filter any, options ...Option) (Page[T], error) {
	chosen, err := t.model.selectionOf(filter, options)
	if err != nil {
		return Page[T]{}, err
	}

	total, err := t.rows.count(ctx, chosen.where)
	if err != nil {
		return Page[T]{}, err
	}

	models, err := t.selected(ctx, chosen, page)

	return Page[T]{Entries: models, Total: total, Request: page}, err
}

// First returns the first model equal to every field of the filter, in the order of SortBy, and whether there is
// one: the user of an email, to sign in.
func (t *Table[T]) First(ctx context.Context, filter any, options ...Option) (T, bool, error) {
	chosen, err := t.model.selectionOf(filter, options)
	if err != nil {
		return *new(T), false, err
	}

	models, err := t.selected(ctx, chosen, PageRequest{Number: 1, Size: 1})
	if len(models) == 0 {
		return *new(T), false, err
	}

	return models[0], true, nil
}

// Find returns the model, or a *domain.NotFoundError when it does not exist.
func (t *Table[T]) Find(ctx context.Context, id int) (T, error) {
	return t.find(ctx, id, "")
}

// FindMany returns the models of the ids that exist, by id, in one query: the authors of a page of books.
func (t *Table[T]) FindMany(ctx context.Context, ids []int) (map[int]T, error) {
	if len(ids) == 0 {
		return map[int]T{}, nil
	}

	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}

	models, err := t.query(ctx, " WHERE id IN ("+repeated(t.rows.idParameter(), len(ids))+")", args)
	found := make(map[int]T, len(models))

	for _, model := range models {
		found[int(reflect.ValueOf(model).FieldByName("ID").Int())] = model
	}

	return found, err
}

// find reads the row of the id; the lock is the SQL that holds it until the end of the transaction.
func (t *Table[T]) find(ctx context.Context, id int, lock string) (T, error) {
	models, err := t.query(ctx, " WHERE "+t.rows.idIs()+lock, []any{id})
	if err != nil {
		return *new(T), err
	}

	if len(models) == 0 {
		return *new(T), domain.NotFound(fmt.Sprintf("Nothing in %s has the id %d.", t.rows.name, id))
	}

	return models[0], nil
}

// selected reads a page of the selection.
func (t *Table[T]) selected(ctx context.Context, chosen selection, page PageRequest) ([]T, error) {
	condition, args := t.rows.matching(chosen.where)

	return t.query(ctx, condition+t.rows.sortedBy(chosen)+" LIMIT ? OFFSET ?", append(args, page.Size, page.Offset()))
}

// query reads the models of the rows that the end of a SELECT keeps.
func (t *Table[T]) query(ctx context.Context, end string, args []any) ([]T, error) {
	columns := strings.Join(t.rows.quoted(t.model.names()), ", ")
	statement := t.rows.numbered("SELECT " + columns + " FROM " + t.rows.table() + end)

	found, err := t.rows.storage.Connection(ctx).QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}

	defer func() { _ = found.Close() }()

	return t.scanAll(found)
}

// scanAll reads a model from each row, none when a row does not fit the model.
func (t *Table[T]) scanAll(found *sql.Rows) ([]T, error) {
	models := []T{}

	for found.Next() {
		model, err := t.scan(found)
		if err != nil {
			return nil, fmt.Errorf("store: a row of %s does not fit %s: %w", t.model.table, t.model.name, err)
		}

		models = append(models, model)
	}

	return models, found.Err()
}

func (t *Table[T]) scan(found *sql.Rows) (T, error) {
	var model T

	fields := reflect.ValueOf(&model).Elem()
	targets := make([]any, len(t.model.columns))

	for i, column := range t.model.columns {
		targets[i] = target(fields.FieldByIndex(column.index))
	}

	err := found.Scan(targets...)

	return model, err
}
