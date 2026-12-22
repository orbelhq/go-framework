package store

import (
	"errors"
	"fmt"
)

// ErrConflict is the error of a write that a constraint refuses: of a SQL table (UNIQUE, foreign key, NOT NULL), or a
// column of a JSON table that the unique rule checks. Two requests that create the same email at the same time both
// pass the unique rule, and the later one is refused. The API answers it with 409.
var ErrConflict = errors.New("the data conflicts with a stored row, such as a value that must be unique")

// conflict wraps the error of a write that a constraint refused, so that errors.Is finds ErrConflict.
func conflict(err error) error {
	return fmt.Errorf("%w: %w", ErrConflict, err)
}
