package database_test

import (
	"errors"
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
	for _, test := range []struct {
		dialect  database.Dialect
		err      error
		conflict bool
	}{
		{database.Postgres, postgresError("23505"), true},
		{database.Postgres, postgresError("42P01"), false},
		{database.Postgres, sqliteError(2067), false},
		{database.SQLite, sqliteError(2067), true},
		{database.SQLite, sqliteError(1), false},
		{database.SQLite, postgresError("23505"), false},
		{database.MySQL, errors.New("Error 1062 (23000): Duplicate entry 'a' for key 'email'"), true},
		{database.MySQL, errors.New("Error 1146 (42S02): Table 'shop.nope' doesn't exist"), false},
	} {
		if got := test.dialect.IsConstraintViolation(test.err); got != test.conflict {
			t.Errorf("%s: IsConstraintViolation(%v) = %v, want %v", test.dialect.Name(), test.err, got, test.conflict)
		}
	}
}

func TestEachDialectWritesItsOwnSQL(t *testing.T) {
	for _, test := range []struct {
		dialect                       database.Dialect
		name, placeholder, quoted, id string
		returnsID, commitsDDL         bool
	}{
		{database.SQLite, "sqlite", "?", `"rank"`, "?", true, false},
		{database.Postgres, "postgres", "$2", `"rank"`, "CAST($2 AS BIGINT)", true, false},
		{database.MySQL, "mysql", "?", "`rank`", "?", false, true},
	} {
		d := test.dialect
		got := []any{
			d.Name(), d.Placeholder(2), d.Quote("rank"), d.IDParameter(d.Placeholder(2)), d.ReturnsID(), d.CommitsDDL(),
		}
		want := []any{test.name, test.placeholder, test.quoted, test.id, test.returnsID, test.commitsDDL}

		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%s: got %v, want %v", d.Name(), got, want)

				break
			}
		}
	}
}
