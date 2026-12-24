package store

import (
	"context"
	"errors"

	"github.com/orbelhq/go-framework/v2/domain"
)

// conflictError is the error of a write that a constraint of the database refused: a unique value, or a foreign key.
type conflictError struct{ error }

// refusal is the error of a failed write: a conflictError when a constraint refused it.
func (r rows) refusal(err error) error {
	if err != nil && r.dialect().IsConflict(err) {
		return &conflictError{err}
	}

	return err
}

// settled runs a write again when a constraint refused it. Two requests that take a unique value at once both pass the
// check of the table, and the database refuses the second, which stored nothing: run again, its check finds the value
// and names the field. In a transaction, which the refusal may have ended, the write is not run again. What a
// constraint still refuses, such as a row that others refer to, is a refusal of the domain. A replica stores nothing.
func settled(ctx context.Context, storage *Storage, write func() error) error {
	if err := storage.writable(); err != nil {
		return err
	}

	err := write()

	if isConflict(err) && storage.transactionOf(ctx) == nil {
		err = write()
	}

	if isConflict(err) {
		return &domain.RefusedError{Message: "The request conflicts with what is stored.", Cause: err}
	}

	return err
}

func isConflict(err error) bool {
	_, ok := errors.AsType[*conflictError](err)

	return ok
}
