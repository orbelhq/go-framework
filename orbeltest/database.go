package orbeltest

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/v2/config"
	"github.com/orbelhq/go-framework/v2/database"
)

// suffix ends the name of a database that the tests erase.
const suffix = "_test"

// server is how the tests renew their database on a server.
type server struct {
	// lock waits for the other packages of the project, which go test runs at once, each in its own process.
	lock string
	// opened asks for the name of the open database, and for what holds its tables: with MySQL, the database itself.
	opened string
	// renew erases that place, in one script that the server ends even when the tests are stopped in the middle.
	renew string
}

var servers = map[database.Dialect]server{
	database.MySQL: {
		lock:   "DO GET_LOCK(CONCAT('orbel.tests.', SHA1(?)), -1)",
		opened: "SELECT DATABASE(), DATABASE()",
		renew:  "DROP DATABASE %[1]s; CREATE DATABASE %[1]s; USE %[1]s",
	},
	database.Postgres: {
		lock:   "SELECT pg_advisory_lock(hashtext($1))",
		opened: "SELECT current_database(), current_schema()",
		renew:  "DROP SCHEMA %[1]s CASCADE; CREATE SCHEMA %[1]s",
	},
}

// locked are the databases that this process has locked, each by the only connection of its pool, which never closes:
// the lock lasts as long as the process. No test runs beside another one here, see newDatabase.
var locked = map[string]*database.DB{}

// newDatabase gives the URL of an empty database for the test: a file of the folder with SQLite. On a server, it is
// app_test beside the app of DATABASE_URL, which the project creates once, and which the tests share: Setenv stops one
// that calls t.Parallel.
func newDatabase(tb testing.TB, folder string) string {
	tb.Helper()

	env, err := config.Load(filepath.Join(projectFolder(), ".env"))

	address := env.Get("DATABASE_URL", "sqlite:")
	if strings.HasPrefix(address, "sqlite:") {
		return "sqlite:" + filepath.Join(folder, "database.sqlite")
	}

	tb.Setenv("APP_ENV", "testing")

	address = testURL(address)
	if err := cmp.Or(err, renew(tb.Context(), address)); err != nil {
		tb.Fatalf("cannot renew the database of the tests: %v", err)
	}

	return address
}

// testURL is the address of the database of the tests: shop_test beside shop, with the same user and the same options.
func testURL(address string) string {
	end := len(address)
	if options := strings.IndexAny(address, "?#"); options >= 0 {
		end = options
	}

	return address[:end] + suffix + address[end:]
}

// renew empties the database of a server, for the migrations to write it again: a test sees the rows that they add, and
// none of another test.
func renew(ctx context.Context, address string) error {
	db, err := lockedDatabase(ctx, address)
	if err != nil {
		return err
	}

	var name, place string

	if err := db.QueryRowContext(ctx, servers[db.Dialect].opened).Scan(&name, &place); err != nil {
		return err
	}

	if !strings.HasSuffix(name, suffix) {
		return fmt.Errorf("the name of a database that they erase ends with %s, and %s does not", suffix, name)
	}

	_, err = db.ExecContext(ctx, fmt.Sprintf(servers[db.Dialect].renew, db.Dialect.Quote(place)))

	return err
}

// lockedDatabase is the database of the address, locked for this process.
func lockedDatabase(ctx context.Context, address string) (*database.DB, error) {
	if db := locked[address]; db != nil {
		return db, nil
	}

	outside, name := entrance(address)

	db, err := database.OpenForMigrations(ctx, outside)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(1)

	if err := enter(ctx, db, name); err != nil {
		return nil, errors.Join(err, db.Close())
	}

	locked[address] = db

	return db, nil
}

// entrance is where a package waits for the database of the address, whose name it gives too. MySQL erases the whole
// database, and refuses whoever connects to it meanwhile: the package waits in another one, that every user can open.
// An address that cannot be read is left as it is: opening it says why.
func entrance(address string) (outside, name string) {
	parsed, err := url.Parse(address)
	if err != nil {
		return address, ""
	}

	name = strings.TrimPrefix(parsed.Path, "/")

	if parsed.Scheme == "mysql" {
		parsed.Path = "/information_schema"
	}

	return parsed.String(), name
}

// enter locks the database of this name, then opens it when the connection is in another one.
func enter(ctx context.Context, db *database.DB, name string) error {
	if _, err := db.ExecContext(ctx, servers[db.Dialect].lock, name); err != nil || db.Dialect != database.MySQL {
		return err
	}

	_, err := db.ExecContext(ctx, "USE "+db.Dialect.Quote(name))

	return err
}
