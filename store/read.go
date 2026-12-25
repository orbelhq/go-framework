package store

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"strings"

	"github.com/orbelhq/go-framework/v3/domain"
)

// Paginate returns one page of the models equal to every field of the filter, a struct such as the ListParams of a
// route, in the order of SortBy: users.Paginate(ctx, page, filter, store.SortBy("-id")). A field of the query of the
// URL that is empty filters nothing; nil filters nothing. The database counts the rows, and reads those before the
// page: index the fields that filter and sort a large table.
func (t *KeyedTable[T, ID]) Paginate(
	ctx context.Context, page PageRequest, filter any, options ...Option,
) (Page[T], error) {
	chosen, err := t.model.selectionOf(filter, options)
	if err != nil {
		return Page[T]{}, err
	}

	total, err := t.rows.count(ctx, chosen.where)
	if err != nil {
		return Page[T]{}, err
	}

	// A page past the end is empty: the database would read every row before it to find none.
	if page.Offset() >= total {
		return Page[T]{Entries: []T{}, Total: total, Request: page}, nil
	}

	models, err := t.selected(ctx, chosen, page)

	return Page[T]{Entries: models, Total: total, Request: page}, err
}

// First returns the first model equal to every field of the filter, in the order of SortBy, and whether there is
// one: the user of an email, to sign in.
func (t *KeyedTable[T, ID]) First(ctx context.Context, filter any, options ...Option) (T, bool, error) {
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
func (t *KeyedTable[T, ID]) Find(ctx context.Context, id ID) (T, error) {
	return t.find(ctx, id, "")
}

// FindMany returns the models of the ids that exist, by id, in one query: the authors of a page of books.
func (t *KeyedTable[T, ID]) FindMany(ctx context.Context, ids []ID) (map[ID]T, error) {
	if len(ids) == 0 {
		return map[ID]T{}, nil
	}

	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}

	models, err := t.query(ctx, " WHERE id IN ("+repeated(t.rows.idParameter(), len(ids))+")", args)
	found := make(map[ID]T, len(models))

	for _, model := range models {
		id, _ := reflect.TypeAssert[ID](reflect.ValueOf(model).FieldByName("ID"))
		found[id] = model
	}

	return found, err
}

// find reads the row of the id; the lock is the SQL that holds it until the end of the transaction.
func (t *KeyedTable[T, ID]) find(ctx context.Context, id any, lock string) (T, error) {
	models, err := t.query(ctx, " WHERE "+t.rows.idIs()+lock, []any{id})
	if err != nil {
		return *new(T), err
	}

	if len(models) == 0 {
		return *new(T), domain.NotFound(fmt.Sprintf("Nothing in %s has the id %v.", t.rows.name, id))
	}

	return models[0], nil
}

// selected reads a page of the selection.
func (t *KeyedTable[T, ID]) selected(ctx context.Context, chosen selection, page PageRequest) ([]T, error) {
	condition, args := t.rows.matching(chosen.where)

	return t.query(ctx, condition+t.rows.sortedBy(chosen)+" LIMIT ? OFFSET ?", append(args, page.Size, page.Offset()))
}

// query reads the models of the rows that the end of a SELECT keeps.
func (t *KeyedTable[T, ID]) query(ctx context.Context, end string, args []any) ([]T, error) {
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
func (t *KeyedTable[T, ID]) scanAll(found *sql.Rows) ([]T, error) {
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

func (t *KeyedTable[T, ID]) scan(found *sql.Rows) (T, error) {
	var model T

	fields := reflect.ValueOf(&model).Elem()
	targets := make([]any, len(t.model.columns))

	for i, column := range t.model.columns {
		targets[i] = target(fields.FieldByIndex(column.index))
	}

	err := found.Scan(targets...)

	return model, err
}
