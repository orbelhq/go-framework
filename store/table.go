package store

import (
	"context"
	"reflect"

	"github.com/orbelhq/go-framework/v2/domain"
)

// Table keeps one model in the table named after it: User in users, OrderLine in order_lines. The model is a struct
// with json tags in snake_case and an ID int tagged "id"; a field tagged store:"unique" is one that no two rows share,
// by a UNIQUE constraint of its migration.
//
// The values of Create, Update and Paginate are structs too, such as the params of a route, read through their json
// tags: a field tagged omitempty is left out when it is empty, and a field of the path is never written.
type Table[T any] struct {
	rows  rows
	model model
}

// NewTable returns the table of the model: store.NewTable[User](storage). It panics on a struct that is not a model.
func NewTable[T any](storage *Storage) *Table[T] {
	read := modelOf(reflect.TypeFor[T]())

	return &Table[T]{rows: rows{storage: storage, name: read.table}, model: read}
}

// Create stores a model from the values, such as the CreateParams of a route, and returns it with its id, or a
// *domain.TakenError when another row holds one of its unique values.
func (t *Table[T]) Create(ctx context.Context, values any) (T, error) {
	var created T

	given, err := t.given(values)
	if err != nil {
		return created, err
	}

	err = settled(ctx, t.rows.storage, func() error {
		created, err = t.insert(ctx, given)

		return err
	})

	return created, err
}

// Check refuses, by an error, a stored model that may not be written over: orbel.Precondition gives the one of
// If-Match.
type Check[T any] func(stored T) error

// Update changes the fields of the values, such as the UpdateParams of a route, once the checks accept the stored
// model, and returns the model. Its errors are those of Find, of Create and of the checks.
func (t *Table[T]) Update(ctx context.Context, id int, values any, checks ...Check[T]) (T, error) {
	given, err := t.given(values)
	if err != nil {
		return *new(T), err
	}

	return t.rewrite(ctx, id, func(stored T) (*row, error) {
		return given, checked(stored, checks)
	})
}

// Change applies a rule of the model to the stored one, which no other request changes meanwhile, and stores what the
// rule changed, or nothing when it refuses: users.Change(ctx, id, (*User).Deactivate). Of two requests at once, the
// second gets what the first stored.
func (t *Table[T]) Change(ctx context.Context, id int, rule func(stored *T) error) (T, error) {
	return t.rewrite(ctx, id, func(stored T) (*row, error) {
		before, err := t.whole(stored)
		if err != nil {
			return nil, err
		}

		if err := rule(&stored); err != nil {
			return nil, err
		}

		after, err := t.whole(stored)
		if err != nil {
			return nil, err
		}

		return after.changedSince(before), nil
	})
}

// whole is every column of the model but its id.
func (t *Table[T]) whole(stored T) (*row, error) {
	return fill(reflect.ValueOf(stored), t.model.stored())
}

// Delete removes the model once the checks accept it. It returns a *domain.NotFoundError when it does not exist, and a
// *domain.RefusedError when a foreign key of the database refuses it.
func (t *Table[T]) Delete(ctx context.Context, id int, checks ...Check[T]) error {
	return t.hold(ctx, id, func(ctx context.Context, stored T) error {
		if err := checked(stored, checks); err != nil {
			return err
		}

		return t.rows.delete(ctx, id)
	})
}

// checked is the first refusal of the checks.
func checked[T any](stored T, checks []Check[T]) error {
	for _, check := range checks {
		if err := check(stored); err != nil {
			return err
		}
	}

	return nil
}

// given reads the values of a write, whose fields must be columns of the model.
func (t *Table[T]) given(values any) (*row, error) {
	given, err := rowOf(values)
	if err != nil {
		return nil, err
	}

	return given, t.model.refuseUnknown(given.columns)
}

// insert stores the values and reads the new model.
func (t *Table[T]) insert(ctx context.Context, given *row) (T, error) {
	if err := t.checkFree(ctx, given, 0); err != nil {
		return *new(T), err
	}

	id, err := t.rows.insert(ctx, given)
	if err != nil {
		return *new(T), err
	}

	return t.Find(ctx, id)
}

// hold reads the model of the id and gives it to the write, in a transaction that holds its row.
func (t *Table[T]) hold(ctx context.Context, id int, write func(ctx context.Context, stored T) error) error {
	storage := t.rows.storage
	held := func(ctx context.Context) error {
		stored, err := t.find(ctx, id, t.rows.dialect().LockRow())
		if err != nil {
			return err
		}

		return write(ctx, stored)
	}

	return settled(ctx, storage, func() error { return storage.Transaction(ctx, held) })
}

// rewrite stores the values that next makes of the model of the id, which it holds, and reads it again.
func (t *Table[T]) rewrite(ctx context.Context, id int, next func(stored T) (*row, error)) (T, error) {
	var written T

	err := t.hold(ctx, id, func(ctx context.Context, stored T) error {
		given, err := next(stored)
		if err != nil {
			return err
		}

		written, err = t.replace(ctx, id, given)

		return err
	})

	return written, err
}

// replace stores the values in the row of the id, and reads the model again.
func (t *Table[T]) replace(ctx context.Context, id int, given *row) (T, error) {
	if err := t.checkFree(ctx, given, id); err != nil {
		return *new(T), err
	}

	if err := t.rows.update(ctx, id, given); err != nil {
		return *new(T), err
	}

	return t.Find(ctx, id)
}

// checkFree refuses a unique value that another row than id holds. A NULL is never a duplicate.
func (t *Table[T]) checkFree(ctx context.Context, given *row, id int) error {
	for _, name := range t.model.uniqueNames() {
		value, _ := given.valueOf(name)
		if value == nil {
			continue
		}

		held, err := t.rows.isHeld(ctx, row{columns: []string{name}, values: []any{value}}, id)
		if err != nil || held {
			return takenOr(err, name)
		}
	}

	return nil
}

func takenOr(err error, field string) error {
	if err != nil {
		return err
	}

	return domain.Taken(field)
}
