package database_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/v2/database"
)

type postgresError string

func (e postgresError) Error() string    { return "postgres error" }
func (e postgresError) SQLState() string { return string(e) }

type sqliteError int

func (e sqliteError) Error() string { return "sqlite error" }
func (e sqliteError) Code() int     { return int(e) }

// writeErrors are errors of a write, and whether each is a conflict with another row.
var writeErrors = []struct {
	dialect  database.Dialect
	err      error
	conflict bool
}{
	{database.Postgres, postgresError("23505"), true}, {database.Postgres, postgresError("23502"), false},
	{database.Postgres, sqliteError(2067), false}, {database.SQLite, sqliteError(2067), true},
	{database.SQLite, sqliteError(1299), false}, {database.SQLite, postgresError("23505"), false},
	{database.MySQL, errors.New("Error 1062 (23000): Duplicate entry 'a' for key 'email'"), true},
	{database.MySQL, errors.New("Error 1048 (23000): Column 'email' cannot be null"), false},
	{database.MySQL, errors.New("Error 1146 (42S02): Table 'shop.nope' doesn't exist"), false},
}

func TestEachDialectTellsAConflictItsOwnWay(t *testing.T) {
	got, want := make([]bool, len(writeErrors)), make([]bool, len(writeErrors))

	for i, test := range writeErrors {
		got[i], want[i] = test.dialect.IsConflict(test.err), test.conflict
	}

	if !slices.Equal(got, want) {
		t.Errorf("IsConflict = %v, want %v", got, want)
	}
}

func TestEachDialectWritesItsOwnSQL(t *testing.T) {
	want := [][]any{
		{"sqlite", "?", `"rank"`, "?", true, false, ""},
		{"postgres", "$2", `"rank"`, "CAST($2 AS BIGINT)", true, false, " FOR UPDATE"},
		{"mysql", "?", "`rank`", "?", false, true, " FOR UPDATE"},
	}
	got := make([][]any, 0, len(want))

	for _, d := range []database.Dialect{database.SQLite, database.Postgres, database.MySQL} {
		got = append(got, []any{
			d.Name(), d.Placeholder(2), d.Quote("rank"), d.IDParameter(d.Placeholder(2)), d.ReturnsID(), d.CommitsDDL(),
			d.LockRow(),
		})
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("name, placeholder, quote, id parameter, returns id, commits DDL, lock = %v, want %v", got, want)
	}
}
