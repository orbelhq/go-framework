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

// conflictOr wraps a constraint violation in ErrConflict and returns any other error as it is. The drivers do not
// share an error type: PostgreSQL gives its SQLSTATE, SQLite its result code, and MySQL its SQLSTATE in the message.
func conflictOr(err error) error {
	if err == nil || !violatesConstraint(err) {
		return err
	}

	return fmt.Errorf("%w: %w", ErrConflict, err)
}

func violatesConstraint(err error) bool {
	var state interface{ SQLState() string }

	if errors.As(err, &state) {
		return strings.HasPrefix(state.SQLState(), "23")
	}

	var coded interface{ Code() int }

	if errors.As(err, &coded) {
		return coded.Code()&0xff == sqliteConstraint
	}

	return mysqlConstraint.MatchString(err.Error())
}
