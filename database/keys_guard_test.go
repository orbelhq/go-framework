package database_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/v3/database"
)

func TestMigrateReportsAConnectionItCannotTake(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := database.Migrate(ctx, open(t), t.TempDir()); !errors.Is(err, context.Canceled) {
		t.Errorf("Migrate with an ended context = %v, want %v", err, context.Canceled)
	}
}

func TestMigrateReportsTheForeignKeysItCannotGuardAndTurnsThemBackOn(t *testing.T) {
	for _, statement := range []refusal{
		{"PRAGMA foreign_keys", 0}, {countViolations, 0}, {countViolations, 1}, {orphansOfTheDatabase, 0},
		{"PRAGMA foreign_keys = OFF", 0}, {"PRAGMA foreign_keys = ON", 0}, {"PRAGMA foreign_keys", 1},
	} {
		t.Run(fmt.Sprint(statement), statement.reported)
	}
}

func TestThePoolHasItsKeysOnWhenTheContextOfMigrateEndsDuringAFile(t *testing.T) {
	if db := endedAt(t, createOrders); !keysOn(t, db) {
		t.Error("the connection of the pool has its foreign keys off")
	}
}

func TestMigrateTurnsTheForeignKeysBackOnWhenItsContextEndsAsItTurnsThemOff(t *testing.T) {
	db := endedAt(t, "PRAGMA foreign_keys = OFF")
	if kept := db.Stats().OpenConnections; kept != 1 || !keysOn(t, db) {
		t.Errorf("%d connections kept, the keys on %t, want the connection of the run, its keys on", kept,
			keysOn(t, db))
	}
}

func TestMigrateClosesAConnectionWhoseKeysStayOff(t *testing.T) {
	db := hooked(t, keepingKeysOff)
	dir := t.TempDir()
	write(t, filepath.Join(dir, "0001_create_orders.sql"), createOrders)

	_, err := database.Migrate(t.Context(), db, dir)
	const stayOff = "the foreign keys stay off: the connection is closed rather than given back"
	if kept := db.Stats().OpenConnections; fmt.Sprint(err) != stayOff || kept != 0 {
		t.Errorf("Migrate = %v with %d connections kept, want the keys reported and the connection closed", err, kept)
	}
}

func TestMigrateNamesTheFileWhoseForeignKeysItCannotCount(t *testing.T) {
	db := hooked(t, refusal{countViolations, 0}.hook())
	_, err := database.Migrate(t.Context(), db, threeFiles(t))

	want := "0001_create_orders.sql: cannot check the foreign keys: refused"
	if !strings.HasPrefix(fmt.Sprint(err), want) {
		t.Errorf("Migrate = %v, want %q", err, want)
	}
}

// endedAt runs Migrate, its context ended as the statement is prepared, and gives its database.
func endedAt(t *testing.T, statement string) *database.DB {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	db := hooked(t, cancelling(statement, cancel))
	if _, err := database.Migrate(ctx, db, threeFiles(t)); !errors.Is(err, context.Canceled) {
		t.Errorf("Migrate = %v, want %v", err, context.Canceled)
	}

	return db
}

func TestARunWithNothingToApplyDoesNotScanTheDatabase(t *testing.T) {
	notScanned(t, database.SQLite, t.TempDir())
}

func TestARunOnAnotherDatabaseDoesNotGuardTheKeysOfSQLite(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "0001_create_orders.sql"), createOrders)
	notScanned(t, database.Postgres, dir)
}

// countViolations and orphansOfTheDatabase are the statements that read the rows without their parent row.
const (
	countViolations      = "SELECT count(*) FROM pragma_foreign_key_check"
	orphansOfTheDatabase = `SELECT group_concat(CASE WHEN rowid IS NULL THEN 'a row of ' || "table" ` +
		`ELSE "table" || ' row ' || rowid END || ' with no row in ' || parent, ', ') ` +
		`FROM (SELECT * FROM pragma_foreign_key_check LIMIT ?)`
)

// notScanned fails the test unless Migrate, with the dialect and the files of dir, sends no pragma.
func notScanned(t *testing.T, dialect database.Dialect, dir string) {
	t.Helper()

	db := hooked(t, refusingPragmas)
	if _, err := database.Migrate(t.Context(), as(db, dialect), dir); err != nil {
		t.Errorf("Migrate = %v, want no pragma sent", err)
	}
}

// refusal is a statement that the database refuses, after it has run it a number of times.
type refusal struct {
	statement string
	after     int
}

// reported fails the test unless Migrate reports the refused statement, and the connection has its keys on after.
func (r refusal) reported(t *testing.T) {
	db := hooked(t, r.hook())
	if _, err := database.Migrate(t.Context(), db, threeFiles(t)); !errors.Is(err, errRefused) {
		t.Errorf("Migrate = %v, want %v", err, errRefused)
	}

	if !keysOn(t, db) {
		t.Error("the connection of the pool has its foreign keys off after Migrate")
	}
}

var errRefused = errors.New("refused")

// hook refuses the statement once, after it has run it r.after times.
func (r refusal) hook() func(query string) (string, error) {
	left := r.after

	return func(query string) (string, error) {
		if query != r.statement {
			return query, nil
		}

		left--

		return query, refusedAt(left)
	}
}

// refusedAt refuses the statement when no run of it is left before the refusal.
func refusedAt(left int) error {
	if left == -1 {
		return errRefused
	}

	return nil
}

// refusingPragmas refuses every pragma.
func refusingPragmas(query string) (string, error) {
	if strings.Contains(query, "PRAGMA") || strings.Contains(query, "pragma_") {
		return "", errRefused
	}

	return query, nil
}

// keepingKeysOff turns the foreign keys off where the run turns them back on.
func keepingKeysOff(query string) (string, error) {
	return strings.Replace(query, "PRAGMA foreign_keys = ON", "PRAGMA foreign_keys = OFF", 1), nil
}

// cancelling ends the context as the statement is prepared.
func cancelling(statement string, cancel context.CancelFunc) func(query string) (string, error) {
	return func(query string) (string, error) {
		if query == statement {
			cancel()
		}

		return query, nil
	}
}

// threeFiles is a folder of migrations, each of one statement, whose last leaves a row without its parent row.
func threeFiles(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	writeAll(t, dir, map[string]string{
		"0001_create_orders.sql": createOrders, "0002_create_deliveries.sql": createDeliveries,
		"0003_create_orphan.sql": orphanDelivery,
	})

	return dir
}

// hooked is a SQLite database of one connection, the foreign keys on, that gives each statement to the hook before it
// prepares it, and refuses it when the hook answers an error.
func hooked(t *testing.T, hook func(query string) (string, error)) *database.DB {
	t.Helper()

	return hookedAt(t, filepath.Join(t.TempDir(), "app.sqlite"), hook)
}

// hookedAt is hooked, on the database file at the path.
func hookedAt(t *testing.T, path string, hook func(query string) (string, error)) *database.DB {
	t.Helper()

	db := sql.OpenDB(hookedDatabase{base: open(t).Driver(), name: path, hook: hook})
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	return &database.DB{DB: db, Dialect: database.SQLite}
}

// keysOn tells whether the connection of the pool enforces the foreign keys.
func keysOn(t *testing.T, db *database.DB) bool {
	t.Helper()

	var on bool
	if err := db.QueryRowContext(context.WithoutCancel(t.Context()), "PRAGMA foreign_keys").Scan(&on); err != nil {
		t.Fatal(err)
	}

	return on
}

// hookedDatabase is the driver of hooked.
type hookedDatabase struct {
	base driver.Driver
	name string
	hook func(query string) (string, error)
}

func (d hookedDatabase) Connect(context.Context) (driver.Conn, error) {
	conn, err := d.base.Open(d.name + "?_pragma=foreign_keys(1)")

	return hookedConn{Conn: conn, hook: d.hook}, err
}

func (d hookedDatabase) Driver() driver.Driver { return d.base }

// hookedConn prepares each statement, so that its hook sees them all.
type hookedConn struct {
	driver.Conn
	hook func(query string) (string, error)
}

func (c hookedConn) Prepare(query string) (driver.Stmt, error) {
	query, err := c.hook(query)
	if err != nil {
		return nil, err
	}

	// SQLite stands in for the other databases, whose settings it does not know.
	if strings.HasPrefix(query, "SET ") {
		query = "SELECT 1"
	}

	return c.Conn.Prepare(query)
}
