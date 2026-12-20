package data

import (
	"errors"
	"testing"
)

func TestPostgreSQLNumbersThePlaceholders(t *testing.T) {
	statement := "UPDATE users SET name = ? WHERE id = ?"

	if got := (sqlTable{dialect: "postgres"}).placeholders(statement); got != "UPDATE users SET name = $1 WHERE id = $2" {
		t.Errorf("postgres = %q", got)
	}

	if got := (sqlTable{dialect: "mysql"}).placeholders(statement); got != statement {
		t.Errorf("mysql = %q", got)
	}
}

type stateError string

func (e stateError) Error() string    { return "postgres error" }
func (e stateError) SQLState() string { return string(e) }

type codeError int

func (e codeError) Error() string { return "sqlite error" }
func (e codeError) Code() int     { return int(e) }

func TestEachDriverTellsAConstraintViolationItsOwnWay(t *testing.T) {
	for err, conflict := range map[error]bool{
		stateError("23505"): true, stateError("42P01"): false, codeError(2067): true, codeError(1): false,
		errors.New("Error 1062 (23000): Duplicate entry 'a' for key 'email'"): true,
		errors.New("Error 1146 (42S02): Table 'shop.nope' doesn't exist"):     false,
	} {
		if got := errors.Is(conflictOr(err), ErrConflict); got != conflict {
			t.Errorf("conflictOr(%v) is a conflict: %v, want %v", err, got, conflict)
		}
	}
}
