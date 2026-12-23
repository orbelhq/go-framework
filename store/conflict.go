package store

import (
	"errors"
	"fmt"
)

// ErrConflict is the error of a write that a constraint refuses: of a SQL table (UNIQUE, foreign key, NOT NULL), or a
// column of a JSON table that the unique rule checks, or of a seed whose row holds such a value. Two requests that
// create the same email at the same time both pass the unique rule, and the later one is refused. The API answers it
// with 409.
var ErrConflict = errors.New("the data conflicts with a stored row, such as a value that must be unique")

// conflict wraps the error of a write that a constraint refused, so that errors.Is finds ErrConflict.
func conflict(err error) error {
	return fmt.Errorf("%w: %w", ErrConflict, err)
}

// held is the ErrConflict of a value of a unique column that another row of the table holds.
func held(table, column string, value any) error {
	return conflict(fmt.Errorf("another row of %s holds the %s %v", table, column, value))
}

// ErrFull is the error of an insert or an update that would give a JSON table a file above 8 MiB. Reads and deletes
// still work. The API answers it with 507, and logs which table must move to the database.
var ErrFull = errors.New("the storage is full")

// full is ErrFull with the file of the table and what to do, for the log.
func full(file string) error {
	return fmt.Errorf("%w: %s would exceed %d MiB, move its rows to a database with STORAGE_DRIVER=database",
		ErrFull, file, maxFileBytes>>20)
}
