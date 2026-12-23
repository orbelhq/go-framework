package orbeltest_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/v2/orbeltest"
)

// fakeServer stands for a driver of PostgreSQL or MySQL. Its database is the one that its source names, but on the host
// other, and it refuses the statement that starts with the name of its host.
type fakeServer struct {
	statements *[]string
	source     string
}

// ran are the statements that the fake servers got.
var ran []string

func init() {
	sql.Register("pgx", fakeServer{statements: &ran})
	sql.Register("mysql", fakeServer{statements: &ran})
}

func (f fakeServer) Open(source string) (driver.Conn, error) {
	return fakeServer{statements: f.statements, source: source}, nil
}

func (fakeServer) Prepare(string) (driver.Stmt, error) { return nil, errRefused }
func (fakeServer) Begin() (driver.Tx, error)           { return nil, errRefused }
func (fakeServer) Close() error                        { return nil }

var errRefused = errors.New("refused")

// refuses keeps the statement, and tells whether the server refuses it.
func (f fakeServer) refuses(statement string) error {
	*f.statements = append(*f.statements, statement)

	first, _, _ := strings.Cut(strings.ToLower(statement), " ")
	if strings.Contains(f.source, "@"+first) || strings.Contains(f.source, "@tcp("+first) {
		return errRefused
	}

	return nil
}

func (f fakeServer) ExecContext(_ context.Context, statement string, _ []driver.NamedValue) (driver.Result, error) {
	return driver.ResultNoRows, f.refuses(statement)
}

func (f fakeServer) QueryContext(_ context.Context, statement string, _ []driver.NamedValue) (driver.Rows, error) {
	name := "shop_test"
	if strings.Contains(f.source, "@other") {
		name = "shop"
	}

	return &fakeRow{name: name}, f.refuses(statement)
}

// fakeRow is the row that names the database.
type fakeRow struct {
	name   string
	isRead bool
}

func (*fakeRow) Columns() []string { return []string{"name", "place"} }
func (*fakeRow) Close() error      { return nil }

func (r *fakeRow) Next(values []driver.Value) error {
	if r.isRead {
		return io.EOF
	}

	values[0], values[1], r.isRead = r.name, "tables", true

	return nil
}

// testDatabases are the settings of a project, and the database of its tests with the statements that renew it.
var testDatabases = []struct {
	address, expected string
	statements        []string
}{
	{
		"postgres://ada@db:5432/shop?sslmode=disable", "postgres://ada@db:5432/shop_test?sslmode=disable",
		[]string{
			"SELECT pg_advisory_lock(hashtext($1))", "SELECT current_database(), current_schema()",
			`DROP SCHEMA "tables" CASCADE; CREATE SCHEMA "tables"`, "SELECT current_database(), current_schema()",
			`DROP SCHEMA "tables" CASCADE; CREATE SCHEMA "tables"`,
		},
	},
	{
		"mysql://ada@db/shop", "mysql://ada@db/shop_test",
		[]string{
			"DO GET_LOCK(CONCAT('orbel.tests.', SHA1(?)), -1)", "USE `shop_test`", "SELECT DATABASE(), DATABASE()",
			"DROP DATABASE `tables`; CREATE DATABASE `tables`; USE `tables`", "SELECT DATABASE(), DATABASE()",
			"DROP DATABASE `tables`; CREATE DATABASE `tables`; USE `tables`",
		},
	},
}

func TestTheTestsHaveADatabaseOfTheirOwnOnAServer(t *testing.T) {
	for _, test := range testDatabases {
		t.Setenv("DATABASE_URL", test.address)

		ran = nil
		first, second := orbeltest.Config(t).DatabaseURL, orbeltest.Config(t).DatabaseURL

		if first != test.expected || second != first || !slices.Equal(ran, test.statements) {
			t.Errorf("databases = %s and %s, want %s; statements = %q", first, second, test.expected, ran)
		}
	}
}

func TestTheDatabaseOfTheTestsIsInAFileWithSQLite(t *testing.T) {
	t.Setenv("DATABASE_URL", "sqlite:storage/database.sqlite")

	if address := orbeltest.Config(t).DatabaseURL; !strings.HasPrefix(address, "sqlite:"+os.TempDir()) {
		t.Errorf("database = %s, want one in the temporary folder", address)
	}
}

func TestADatabaseThatCannotBeRenewedFailsTheTest(t *testing.T) {
	for address, want := range map[string]string{
		"postgres://ada@other/shop":  "the name of a database that they erase ends with _test, and shop does not",
		"postgres://ada@select/shop": "refused",
		"mysql://ada@do/shop":        "refused",
		"mysql://ada@use/shop":       "refused",
		"mysql://ada@select/shop":    "refused",
		"mysql://ada@drop/shop":      "refused",
		"mysql://ada@db:port/shop":   "orbel: DATABASE_URL is not a URL",
		"oracle://ada@db/shop":       `orbel: DATABASE_URL starts with`,
	} {
		t.Setenv("DATABASE_URL", address)
		failsWith(t, "cannot renew the database of the tests: "+want, func(tb testing.TB) {
			tb.Helper()
			orbeltest.Config(tb)
		})
	}
}

func TestTheDatabaseOfTheTestsFollowsTheEnvFile(t *testing.T) {
	folder := t.TempDir()
	t.Chdir(folder)
	t.Setenv("DATABASE_URL", "")

	err := errors.Join(
		os.Unsetenv("DATABASE_URL"),
		os.WriteFile(filepath.Join(folder, "go.mod"), nil, 0o600),
		os.WriteFile(filepath.Join(folder, ".env"), []byte("DATABASE_URL=mysql://ada@db/shop\n"), 0o600),
	)

	if address := orbeltest.Config(t).DatabaseURL; err != nil || address != "mysql://ada@db/shop_test" {
		t.Errorf("database = %s, %v, want the one beside that of .env", address, err)
	}
}
