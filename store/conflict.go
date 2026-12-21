package store

import (
	"errors"
	"fmt"
)

// ErrConflict is the error of a write that a constraint of the SQL table refuses (UNIQUE, foreign key, NOT NULL),
// such as two requests that create the same email at the same time after both passed the unique rule. The API
// answers it with 409.
var ErrConflict = errors.New("the data conflicts with a stored row, such as a value that must be unique")

// conflict wraps the error of a write that a constraint refused, so that errors.Is finds ErrConflict.
func conflict(err error) error {
	return fmt.Errorf("%w: %w", ErrConflict, err)
}
