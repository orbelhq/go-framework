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

// outages are errors of a statement that the database could not answer: busy, or lost.
var outages = []struct {
	dialect    database.Dialect
	err        error
	busy, lost bool
}{
	{database.SQLite, sqliteError(5), true, false}, {database.SQLite, sqliteError(517), true, false},
	{database.SQLite, sqliteError(2067), false, false}, {database.SQLite, postgresError("40P01"), false, false},
	{database.Postgres, postgresError("40P01"), true, false}, {database.Postgres, postgresError("57P01"), false, true},
	{database.Postgres, postgresError("42P01"), false, false}, {database.Postgres, postgresError("57014"), true, false},
	{database.Postgres, errors.New("read the order: conn closed"), false, true},
	{database.MySQL, errors.New("Error 1213 (40001): Deadlock found when trying to get lock"), true, false},
	{database.MySQL, errors.New("save the order: Error 1205 (HY000): Lock wait timeout exceeded"), true, false},
	{database.MySQL, errors.New("Error 3024 (HY000): Query execution was interrupted"), true, false},
	{database.MySQL, errors.New("Error 1020 (HY000): Record has changed since last read in table 'a'"), true, false},
	{database.MySQL, errors.New("Error 1969 (70100): Query execution was interrupted"), true, false},
	{database.MySQL, errors.New("invalid connection"), false, true},
	{database.MySQL, errors.New("Error 1146 (42S02): Table 'shop.nope' doesn't exist"), false, false},
}

func TestEachDialectTellsAnOutageFromAnError(t *testing.T) {
	for _, test := range outages {
		if test.dialect.IsBusy(test.err) != test.busy || test.dialect.IsLost(test.err) != test.lost {
			t.Errorf("%s: %q is not busy = %t, lost = %t", test.dialect.Name(), test.err, test.busy, test.lost)
		}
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

func TestEachDialectInsertsARowThatMayBeThereInItsOwnWords(t *testing.T) {
	for dialect, want := range map[database.Dialect][]string{
		database.SQLite:   {"ON CONFLICT (id) DO NOTHING", "ON CONFLICT (id) DO UPDATE SET a = ?, b = 1"},
		database.Postgres: {"ON CONFLICT (id) DO NOTHING", "ON CONFLICT (id) DO UPDATE SET a = $1, b = 1"},
		database.MySQL:    {"ON DUPLICATE KEY UPDATE id = id", "ON DUPLICATE KEY UPDATE a = ?, b = 1"},
	} {
		got := []string{
			database.OnConflict(dialect, "id"),
			database.OnConflict(dialect, "id", "a = "+dialect.Placeholder(1), "b = 1"),
		}

		if !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", dialect.Name(), got, want)
		}
	}
}
