package database_test

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/v3/database"
)

// orders and deliveries are a parent table and its child table, whose rows go with their order.
const (
	createOrders     = "CREATE TABLE orders (id INTEGER PRIMARY KEY);"
	createDeliveries = "CREATE TABLE deliveries (id INTEGER PRIMARY KEY, " +
		"order_id INTEGER NOT NULL REFERENCES orders (id) ON DELETE CASCADE);"
	orphanDelivery = "INSERT INTO deliveries (order_id) VALUES (9)"
)

func TestSQLiteEnforcesItsForeignKeysByDefault(t *testing.T) {
	refusesOrphans(t, "", true)
}

func TestSQLiteEnforcesItsForeignKeysWithOtherPragmas(t *testing.T) {
	refusesOrphans(t, "?_pragma=busy_timeout(100)", true)
}

func TestSQLiteForeignKeysCanBeTurnedOff(t *testing.T) {
	refusesOrphans(t, "?_pragma=foreign_keys(0)", false)
}

func TestAMigrationRebuildsAParentTableAndKeepsItsChildren(t *testing.T) {
	db, dir := ordered(t, "")
	write(t, filepath.Join(dir, "0003_rebuild_orders.sql"), "CREATE TABLE new_orders (id INTEGER PRIMARY KEY, note TEXT);"+
		"INSERT INTO new_orders (id) SELECT id FROM orders; DROP TABLE orders;"+
		"ALTER TABLE new_orders RENAME TO orders;")

	if got := migrate(t, db, dir); got != "[0003_rebuild_orders.sql] <nil>" || count(t, db, "deliveries") != 1 {
		t.Errorf("Migrate = %s with %d deliveries, want the rebuild with its delivery", got, count(t, db, "deliveries"))
	}
}

func TestAMigrationThatLeavesARowWithoutItsParentFails(t *testing.T) {
	db, dir := ordered(t, "")
	write(t, filepath.Join(dir, "0003_drop_orders.sql"), "DELETE FROM orders;")

	failure := migrate(t, db, dir)
	got := []any{failure, count(t, db, "orders"), statusOf(t, db, dir)[2].AppliedAt == nil}
	failed := "0003_drop_orders.sql: the rows without their parent row go from 0 to 1; the first of the database: " +
		"deliveries row 1 with no row in orders"
	want := []any{"[] " + failed, 1, true}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Migrate, the orders kept and whether the file is pending = %v, want %v", got, want)
	}
}

func TestTheErrorOfAMigrationNamesTenRowsWithoutTheirParent(t *testing.T) {
	db, dir := ordered(t, "")
	write(t, filepath.Join(dir, "0003_more_items.sql"), "INSERT INTO deliveries (order_id) SELECT 9 FROM "+
		"deliveries, orders, (SELECT 1 UNION SELECT 2 UNION SELECT 3 UNION SELECT 4 UNION SELECT 5 UNION SELECT 6 "+
		"UNION SELECT 7 UNION SELECT 8 UNION SELECT 9 UNION SELECT 10 UNION SELECT 11 UNION SELECT 12);")

	if got := migrate(t, db, dir); !strings.Contains(got, "from 0 to 12") || strings.Count(got, "with no row") != 10 {
		t.Errorf("Migrate = %s, want 12 rows counted and 10 named", got)
	}
}

func TestADatabaseThatHoldsARowWithoutItsParentStillRenamesAndRebuildsItsTable(t *testing.T) {
	db, dir := ordered(t, "")
	withoutKeys(t, db, orphanDelivery)
	writeAll(t, dir, map[string]string{
		"0003_rename_deliveries.sql": "ALTER TABLE deliveries RENAME TO shipments;",
		"0004_rebuild_shipments.sql": "CREATE TABLE new_shipments (code TEXT, order_id INTEGER REFERENCES orders (id));" +
			"INSERT INTO new_shipments (order_id) SELECT order_id FROM shipments; DROP TABLE shipments;" +
			"ALTER TABLE new_shipments RENAME TO shipments;",
	})

	if got := migrate(t, db, dir); got != "[0003_rename_deliveries.sql 0004_rebuild_shipments.sql] <nil>" {
		t.Errorf("Migrate = %s, want both files", got)
	}
}

func TestAMigrationThatLeavesOneMoreRowWithoutItsParentFails(t *testing.T) {
	db, dir := ordered(t, "")
	withoutKeys(t, db, orphanDelivery)
	write(t, filepath.Join(dir, "0003_drop_orders.sql"), "DELETE FROM orders;")

	if got := migrate(t, db, dir); !strings.Contains(got, "go from 1 to 2") {
		t.Errorf("Migrate = %s, want the rows without their parent counted from 1 to 2", got)
	}
}

func TestEachMigrationCountsTheRowsWithoutTheirParentAfresh(t *testing.T) {
	db, dir := ordered(t, "")
	withoutKeys(t, db, orphanDelivery)
	writeAll(t, dir, map[string]string{
		"0003_repair_deliveries.sql": "DELETE FROM deliveries WHERE order_id = 9;",
		"0004_drop_orders.sql":       "DELETE FROM orders;",
	})

	if got := migrate(t, db, dir); !strings.HasPrefix(got, "[0003_repair_deliveries.sql] 0004_drop_orders.sql: "+
		"the rows without their parent row go from 0 to 1") {
		t.Errorf("Migrate = %s, want the repair applied and the next file counted from 0", got)
	}
}

func TestAMigrationWaitsForTheLockOfAnotherWriter(t *testing.T) {
	db, dir := ordered(t, "")
	write(t, filepath.Join(dir, "0003_create_notes.sql"), "CREATE TABLE notes (id INTEGER PRIMARY KEY);")

	release := heldWriter(t, db)
	time.AfterFunc(200*time.Millisecond, release)

	if got := migrate(t, db, dir); got != "[0003_create_notes.sql] <nil>" {
		t.Errorf("Migrate = %s, want the file applied once the other writer commits", got)
	}
}

func TestAMigrationOnAReferenceToAColumnThatIsNotAKeyNamesTheTableToRepair(t *testing.T) {
	db, dir := ordered(t, "")
	writeAll(t, dir, map[string]string{
		"0003_create_codes.sql": "CREATE TABLE codes (code TEXT REFERENCES deliveries (order_id));",
		"0004_create_notes.sql": "CREATE TABLE notes (id INTEGER PRIMARY KEY);",
	})

	if got := migrate(t, db, dir); !strings.Contains(got, "0003_create_codes.sql: cannot check the foreign keys") ||
		!strings.Contains(got, `foreign key mismatch - "codes"`) {
		t.Errorf("Migrate = %s, want the file and the table to repair named", got)
	}
}

func TestAMigrationThatLeavesARowWithoutItsParentInATableWithoutRowIDNamesTheTable(t *testing.T) {
	db, dir := ordered(t, "")
	write(t, filepath.Join(dir, "0003_create_codes.sql"), "CREATE TABLE codes (code TEXT PRIMARY KEY, "+
		"order_id INTEGER REFERENCES orders (id)) WITHOUT ROWID; INSERT INTO codes VALUES ('a', 9);")

	want := "the first of the database: a row of codes with no row in orders"
	if got := migrate(t, db, dir); !strings.HasSuffix(got, want) {
		t.Errorf("Migrate = %s, want the table of the row named", got)
	}
}

func TestMigrateLeavesTheForeignKeysThatAProjectTurnedOff(t *testing.T) {
	db, dir := ordered(t, "?_pragma=foreign_keys(0)")
	write(t, filepath.Join(dir, "0003_create_orphan.sql"), orphanDelivery+";")

	if got := migrate(t, db, dir); got != "[0003_create_orphan.sql] <nil>" {
		t.Errorf("Migrate = %s, want the file applied, its keys off", got)
	}
}

func TestMigrateTurnsTheForeignKeysBackOnForTheAPI(t *testing.T) {
	db, _ := ordered(t, "")
	db.SetMaxOpenConns(1)

	if _, err := db.ExecContext(t.Context(), orphanDelivery); err == nil {
		t.Error("the connection of the API takes a row without its parent after Migrate")
	}
}

// heldWriter holds a write on the database from another connection until release is called, or the test ends.
func heldWriter(t *testing.T, db *database.DB) (release func()) {
	t.Helper()

	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := tx.ExecContext(t.Context(), "INSERT INTO orders (id) VALUES (2)"); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = tx.Rollback() })

	return func() { _ = tx.Commit() }
}

// withoutKeys runs the statement on the only connection of the database, its foreign keys off for it.
func withoutKeys(t *testing.T, db *database.DB, statement string) {
	t.Helper()
	db.SetMaxOpenConns(1)
	execute(t, db, "PRAGMA foreign_keys = OFF")
	execute(t, db, statement)
	execute(t, db, "PRAGMA foreign_keys = ON")
}

// refusesOrphans fails the test unless the database of the query refuses a row without its parent, or takes it.
func refusesOrphans(t *testing.T, query string, refused bool) {
	t.Helper()

	db, _ := ordered(t, query)
	if _, err := db.ExecContext(t.Context(), orphanDelivery); (err != nil) != refused {
		t.Errorf("a row without its parent with %q = %v, want refused %t", query, err, refused)
	}
}

// ordered is a SQLite database with the query of its URL, migrated to the orders and a delivery of order 1, and the
// folder of its migrations.
func ordered(t *testing.T, query string) (*database.DB, string) {
	t.Helper()

	db := openURL(t, "sqlite:"+filepath.Join(t.TempDir(), "database.sqlite")+query)
	dir := t.TempDir()
	writeAll(t, dir, map[string]string{
		"0001_create_orders.sql":     createOrders + "INSERT INTO orders (id) VALUES (1);",
		"0002_create_deliveries.sql": createDeliveries + "INSERT INTO deliveries (order_id) VALUES (1);",
	})

	if got := migrate(t, db, dir); got != "[0001_create_orders.sql 0002_create_deliveries.sql] <nil>" {
		t.Fatalf("Migrate = %s", got)
	}

	return db, dir
}

// openURL opens the database of the URL until the test ends.
func openURL(t *testing.T, databaseURL string) *database.DB {
	t.Helper()

	db, err := database.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	return db
}

// count is the number of rows of the table.
func count(t *testing.T, db *database.DB, table string) int {
	t.Helper()

	var rows int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM "+table).Scan(&rows); err != nil {
		t.Fatal(err)
	}

	return rows
}

// execute runs the statement.
func execute(t *testing.T, db *database.DB, statement string) {
	t.Helper()

	if _, err := db.ExecContext(t.Context(), statement); err != nil {
		t.Fatal(err)
	}
}
