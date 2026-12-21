package data

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ErrConflict is the error of a write that a constraint of the SQL table refuses (UNIQUE, foreign key, NOT NULL),
// such as two requests that create the same email at the same time after both passed the unique rule. The API
// answers it with 409.
var ErrConflict = errors.New("the data conflicts with a stored row, such as a value that must be unique")

// sqliteConstraint is SQLITE_CONSTRAINT, the primary result code of every constraint error of SQLite.
const sqliteConstraint = 19

// mysqlConstraint matches the message of a MySQL error of SQLSTATE class 23: "Error 1062 (23000): Duplicate entry".
var mysqlConstraint = regexp.MustCompile(`^Error \d+ \(23\d{3}\)`)

// stateError is a PostgreSQL error, which gives its SQLSTATE.
type stateError interface {
	error
	SQLState() string
}

// codedError is a SQLite error, which gives its extended result code.
type codedError interface {
	error
	Code() int
}

// violatesConstraint tells whether the error of a failed write is a constraint violation. The drivers do not share
// an error type: PostgreSQL gives its SQLSTATE, SQLite its result code, and MySQL its SQLSTATE in the message.
func violatesConstraint(err error) bool {
	if state, ok := errors.AsType[stateError](err); ok {
		return strings.HasPrefix(state.SQLState(), "23")
	}

	if coded, ok := errors.AsType[codedError](err); ok {
		return coded.Code()&0xff == sqliteConstraint
	}

	return mysqlConstraint.MatchString(err.Error())
}

// writeError is the error of a failed write: ErrConflict when a constraint refused it.
func writeError(err error) error {
	if violatesConstraint(err) {
		return fmt.Errorf("%w: %w", ErrConflict, err)
	}

	return err
}
