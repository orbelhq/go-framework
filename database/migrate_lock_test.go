package database_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/v2/database"
)

// takeLock takes the lock of the migrations on MySQL.
const takeLock = "SELECT GET_LOCK(CONCAT('orbel.migrations.', SHA1(DATABASE())), 0)"

func TestOnMySQLARunTakesTheLockBeforeItReadsTheFiles(t *testing.T) {
	sent := []string{}
	db := hooked(t, onMySQL(func(query string) { sent = append(sent, query) }))

	applied, err := database.Migrate(t.Context(), as(db, database.MySQL), twoFiles(t))
	got := []string{fmt.Sprint(applied, " ", err), sent[0], sent[1]}
	if want := []string{
		"[0001_create_orders.sql 0002_create_deliveries.sql] <nil>", takeLock, createMigrations,
	}; !slices.Equal(got, want) {
		t.Errorf("Migrate, then its first two statements = %q, want %q", got, want)
	}
}

func TestTheSessionOfARunEndsWithItsLockAndItsLimits(t *testing.T) {
	broken := t.TempDir()
	write(t, filepath.Join(broken, "0001_broken.sql"), "INSERT INTO nowhere VALUES (1);")

	for _, dialect := range []database.Dialect{database.MySQL, database.Postgres} {
		db := hooked(t, onMySQL(func(string) {}))
		_, err := database.Migrate(t.Context(), as(db, dialect), twoFiles(t))
		_, brokenErr := database.Migrate(t.Context(), as(db, dialect), broken)

		if kept := db.Stats().OpenConnections; err != nil || brokenErr == nil || kept != 0 {
			t.Errorf("Migrate on %s = %v, then %v, %d connections kept, want none", dialect.Name(), err, brokenErr, kept)
		}
	}
}

// The statements that bound the wait of a migration for a table.
const (
	waitForRun    = "SET LOCAL lock_timeout = 0; SET LOCAL statement_timeout = 0"
	boundPostgres = "SET LOCAL lock_timeout = '5s'"
	boundMySQL    = "SET SESSION lock_wait_timeout = 5 /*M!100100 , SESSION max_statement_time = 0 */"
)

func TestAFileWaitsForATable5SecondsAtMost(t *testing.T) {
	postgresClaim := strings.Replace(insertMigration, "(?, ?)", "($1, $2)", 1)

	inOrder(t, database.Postgres, waitForRun, postgresClaim, boundPostgres, "CREATE TABLE a (id INTEGER)")
	inOrder(t, database.MySQL, takeLock, boundMySQL, "CREATE TABLE a (id INTEGER)")
}

// inOrder fails the test unless Migrate, with the dialect and one file, sends the statements in this order.
func inOrder(t *testing.T, dialect database.Dialect, statements ...string) {
	t.Helper()

	sent, dir := []string{}, t.TempDir()
	write(t, filepath.Join(dir, "0001_a.sql"), "CREATE TABLE a (id INTEGER)")

	db := hooked(t, onMySQL(func(query string) { sent = append(sent, query) }))
	_, err := database.Migrate(t.Context(), as(db, dialect), dir)
	sent = slices.DeleteFunc(sent, func(query string) bool { return !slices.Contains(statements, query) })

	if err != nil || !slices.Equal(sent, statements) {
		t.Errorf("Migrate on %s = %v, sent %q, want %q", dialect.Name(), err, sent, statements)
	}
}

func TestAFileThatCannotBoundItsWaitDoesNotRun(t *testing.T) {
	for statement, dialect := range map[string]database.Dialect{
		waitForRun: database.Postgres, boundPostgres: database.Postgres, boundMySQL: database.MySQL,
	} {
		db := hooked(t, giving(statement, ""))
		if applied, err := database.Migrate(t.Context(), as(db, dialect), twoFiles(t)); len(applied) != 0 ||
			!errors.Is(err, errRefused) {
			t.Errorf("Migrate, %q refused = %v, %v, want nothing applied", statement, applied, err)
		}
	}
}

func TestOnMySQLARunStopsWhenItDoesNotGetTheLock(t *testing.T) {
	t.Run("not given", lockRefused("SELECT NULL", "[] cannot take the lock of the migrations of the database"))
	t.Run("failed", lockRefused("", "[] refused"))
}

// lockRefused fails the test unless Migrate, GET_LOCK answered by the query given, applies nothing with the error.
func lockRefused(given, want string) func(*testing.T) {
	return func(t *testing.T) {
		applied, err := database.Migrate(t.Context(), as(hooked(t, giving(takeLock, given)), database.MySQL), twoFiles(t))
		if got := fmt.Sprint(applied, " ", err); got != want {
			t.Errorf("Migrate = %s, want %s", got, want)
		}
	}
}

func TestOnMySQLARunAsksForTheLockUntilItIsFree(t *testing.T) {
	db := as(hooked(t, freeAfter(takeLock, 2)), database.MySQL)

	if applied, err := database.Migrate(t.Context(), db, twoFiles(t)); len(applied) != 2 || err != nil {
		t.Errorf("Migrate once the lock is free = %v, %v, want both files", applied, err)
	}
}

func TestTheWaitForTheLockEndsWithTheContext(t *testing.T) {
	ctx, stop := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer stop()

	db := hooked(t, giving(takeLock, "SELECT 0"))
	if applied, err := database.Migrate(ctx, as(db, database.MySQL), twoFiles(t)); len(applied) != 0 ||
		!errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Migrate while another run holds the lock = %v, %v, want the end of the context", applied, err)
	}
}

func TestARunSkipsAFileThatAnotherRunAppliedAfterItReadTheStatus(t *testing.T) {
	path, dir := filepath.Join(t.TempDir(), "app.sqlite"), threeFiles(t)
	other := hookedAt(t, path, refusingNothing)
	first := ""
	db := hookedAt(t, path, once(insertMigration, func() { first = migrate(t, other, dir) }))

	if second := migrate(t, db, dir); first != "[0001_create_orders.sql 0002_create_deliveries.sql] "+
		"0003_create_orphan.sql: "+orphansError || second != "[] 0003_create_orphan.sql: "+orphansError {
		t.Errorf("Migrate = %s while another run gave %s, want the files of the other run skipped", second, first)
	}
}

func TestARunReadsAMigrationsTableThatAnotherRunCreatedAsItTriedTo(t *testing.T) {
	path, dir := filepath.Join(t.TempDir(), "app.sqlite"), twoFiles(t)
	migrated := migrate(t, hookedAt(t, path, refusingNothing), dir)

	status, err := database.Status(t.Context(), hookedAt(t, path, refusal{createMigrations, 0}.hook()), dir)
	if got := fmt.Sprint(migrated, applied(status), err); got != "[0001_create_orders.sql 0002_create_deliveries.sql] "+
		"<nil>[true true] <nil>" {
		t.Errorf("Migrate, then Status with the CREATE refused = %s, want the table read", got)
	}
}

func TestAFileThatDeletesItsRowIsRolledBack(t *testing.T) {
	db, dir := open(t), t.TempDir()
	write(t, filepath.Join(dir, "0001_forget.sql"), "CREATE TABLE users (id INTEGER); DELETE FROM migrations;")

	if got := migrate(t, db, dir); got != "[] 0001_forget.sql: the file removed its row from the migrations table" {
		t.Errorf("Migrate = %s, want the file refused", got)
	}
}

// createMigrations and insertMigration are the statements of the migrations table on SQLite.
const (
	createMigrations = "CREATE TABLE IF NOT EXISTS migrations " +
		"(name VARCHAR(255) PRIMARY KEY, applied_at VARCHAR(32) NOT NULL)"
	insertMigration = "INSERT INTO migrations (name, applied_at) VALUES (?, ?)"
)

// orphansError is the error of the third file of threeFiles.
const orphansError = "the rows without their parent row go from 0 to 1; the first of the database: " +
	"deliveries row 1 with no row in orders"

// onMySQL gives each statement to sent and lets SQLite, which knows no lock, stand in for MySQL.
func onMySQL(sent func(query string)) func(query string) (string, error) {
	return func(query string) (string, error) {
		sent(query)

		return strings.NewReplacer(takeLock, "SELECT 1", takePostgres, "SELECT 1", unboundAlone,
			"SELECT 1", boundAlone, "SELECT 1").Replace(query), nil
	}
}

// giving answers the statement with the query given, refuses it when that is empty, and grants the lock to the others.
func giving(statement, given string) func(query string) (string, error) {
	granted := onMySQL(func(string) {})

	return func(query string) (string, error) {
		if query != statement {
			return granted(query)
		}

		if given == "" {
			return "", errRefused
		}

		return given, nil
	}
}

// freeAfter refuses the lock that many times, then grants it.
func freeAfter(statement string, refusals int) func(query string) (string, error) {
	return func(query string) (string, error) {
		if query == statement && refusals > 0 {
			refusals--

			return "SELECT 0", nil
		}

		return giving("", "")(query)
	}
}

// applied tells for each migration whether it is applied.
func applied(status []database.Migration) []bool {
	done := make([]bool, len(status))
	for i, migration := range status {
		done[i] = migration.AppliedAt != nil
	}

	return done
}

// refusingNothing prepares each statement as it is.
func refusingNothing(query string) (string, error) {
	return query, nil
}

// twoFiles is a folder of two migrations that apply.
func twoFiles(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	writeAll(t, dir, map[string]string{
		"0001_create_orders.sql": createOrders, "0002_create_deliveries.sql": createDeliveries,
	})

	return dir
}

// once runs before as the statement is first prepared.
func once(statement string, before func()) func(query string) (string, error) {
	ran := false

	return func(query string) (string, error) {
		if query == statement && !ran {
			ran = true
			before()
		}

		return query, nil
	}
}
