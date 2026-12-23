package store

import (
	"context"
	"fmt"
	"reflect"

	"github.com/orbelhq/go-framework/v2/domain"
)

// Key is the type of the id of a model: a number that the database gives, or a text that the domain gives, such as a
// UUID or a ULID.
type Key interface{ int | ~string }

// Table is the table of a model that the database numbers: ID int.
type Table[T any] = KeyedTable[T, int]

// KeyedTable keeps one model in the table named after it: User in users, OrderLine in order_lines. The model is a
// struct with json tags in snake_case and an ID tagged "id"; a field tagged store:"unique" is one that no two rows
// share, by a UNIQUE constraint of its migration.
//
// The values of Create, Update and Paginate are structs too, such as the params of a route, read through their json
// tags: a field tagged omitempty is left out when it is empty, and a field of the path is never written.
type KeyedTable[T any, ID Key] struct {
	rows  rows
	model model
}

// NewTable returns the table of the model: store.NewTable[User](storage). It panics with a
// *ModelError on a struct that is not a model, which orbel.New returns as an error.
func NewTable[T any](storage *Storage) *Table[T] {
	return NewKeyedTable[T, int](storage)
}

// NewKeyedTable returns the table of a model whose id is of another type, such as ID string for a UUID that the domain
// makes: store.NewKeyedTable[Order, string](storage). It panics with a *ModelError on another
// struct.
func NewKeyedTable[T any, ID Key](storage *Storage) *KeyedTable[T, ID] {
	key := reflect.TypeFor[ID]()
	read := modelOf(reflect.TypeFor[T](), key)

	return &KeyedTable[T, ID]{
		rows: rows{storage: storage, name: read.table, isNumbered: key.Kind() == reflect.Int}, model: read,
	}
}

// Create stores a model from the values, such as the CreateParams of a route, and returns it with its id, or a
// *domain.TakenError when another row holds one of its unique values. The values give the id when it is a text.
func (t *KeyedTable[T, ID]) Create(ctx context.Context, values any) (T, error) {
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
func (t *KeyedTable[T, ID]) Update(ctx context.Context, id ID, values any, checks ...Check[T]) (T, error) {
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
func (t *KeyedTable[T, ID]) Change(ctx context.Context, id ID, rule func(stored *T) error) (T, error) {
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
func (t *KeyedTable[T, ID]) whole(stored T) (*row, error) {
	return fill(reflect.ValueOf(stored), t.model.stored())
}

// Delete removes the model once the checks accept it. It returns a *domain.NotFoundError when it does not exist, and a
// *domain.RefusedError when a foreign key of the database refuses it.
func (t *KeyedTable[T, ID]) Delete(ctx context.Context, id ID, checks ...Check[T]) error {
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
func (t *KeyedTable[T, ID]) given(values any) (*row, error) {
	given, err := rowOf(values)
	if err != nil {
		return nil, err
	}

	return given, t.model.refuseUnknown(given.columns)
}

// insert stores the values and reads the new model.
func (t *KeyedTable[T, ID]) insert(ctx context.Context, given *row) (T, error) {
	if err := t.checkNew(ctx, given); err != nil {
		return *new(T), err
	}

	id, err := t.rows.insert(ctx, given)
	if err != nil {
		return *new(T), err
	}

	return t.find(ctx, id, "")
}

// hold reads the model of the id and gives it to the write, in a transaction that holds its row.
func (t *KeyedTable[T, ID]) hold(ctx context.Context, id any, write func(ctx context.Context, stored T) error) error {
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
func (t *KeyedTable[T, ID]) rewrite(ctx context.Context, id any, next func(stored T) (*row, error)) (T, error) {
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
func (t *KeyedTable[T, ID]) replace(ctx context.Context, id any, given *row) (T, error) {
	if err := t.checkFree(ctx, given, id); err != nil {
		return *new(T), err
	}

	if err := t.rows.update(ctx, id, given); err != nil {
		return *new(T), err
	}

	return t.find(ctx, id, "")
}

// checkNew refuses a new row that takes a value of another one, its id included when the domain gives it.
func (t *KeyedTable[T, ID]) checkNew(ctx context.Context, given *row) error {
	if t.rows.isNumbered {
		return t.checkFree(ctx, given, 0)
	}

	if !given.hasID() {
		return fmt.Errorf("store: a new row of %s needs its id, a text", t.rows.name)
	}

	others, err := t.rows.count(ctx, &row{columns: []string{"id"}, values: []any{given.id}})
	if err != nil || others > 0 {
		return takenOr(err, "id")
	}

	return t.checkFree(ctx, given, given.id)
}

// checkFree refuses a unique value that another row than id holds. A NULL is never a duplicate.
func (t *KeyedTable[T, ID]) checkFree(ctx context.Context, given *row, id any) error {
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
