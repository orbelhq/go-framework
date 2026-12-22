package database_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/database"
)

type postgresError string

func (e postgresError) Error() string    { return "postgres error" }
func (e postgresError) SQLState() string { return string(e) }

type sqliteError int

func (e sqliteError) Error() string { return "sqlite error" }
func (e sqliteError) Code() int     { return int(e) }

func TestEachDialectTellsAConstraintViolationItsOwnWay(t *testing.T) {
	tests := []struct {
		dialect  database.Dialect
		err      error
		conflict bool
	}{
		{database.Postgres, postgresError("23505"), true}, {database.Postgres, postgresError("42P01"), false},
		{database.Postgres, sqliteError(2067), false}, {database.SQLite, sqliteError(2067), true},
		{database.SQLite, sqliteError(1), false}, {database.SQLite, postgresError("23505"), false},
		{database.MySQL, errors.New("Error 1062 (23000): Duplicate entry 'a' for key 'email'"), true},
		{database.MySQL, errors.New("Error 1146 (42S02): Table 'shop.nope' doesn't exist"), false},
	}
	got, want := make([]bool, len(tests)), make([]bool, len(tests))

	for i, test := range tests {
		got[i], want[i] = test.dialect.IsConstraintViolation(test.err), test.conflict
	}

	if !slices.Equal(got, want) {
		t.Errorf("IsConstraintViolation = %v, want %v", got, want)
	}
}

func TestEachDialectWritesItsOwnSQL(t *testing.T) {
	want := [][]any{
		{"sqlite", "?", `"rank"`, "?", true, false},
		{"postgres", "$2", `"rank"`, "CAST($2 AS BIGINT)", true, false},
		{"mysql", "?", "`rank`", "?", false, true},
	}
	got := make([][]any, 0, len(want))

	for _, d := range []database.Dialect{database.SQLite, database.Postgres, database.MySQL} {
		got = append(got, []any{
			d.Name(), d.Placeholder(2), d.Quote("rank"), d.IDParameter(d.Placeholder(2)), d.ReturnsID(), d.CommitsDDL(),
		})
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("name, placeholder, quote, id parameter, returns id, commits DDL = %v, want %v", got, want)
	}
}
