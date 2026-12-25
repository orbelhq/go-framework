package database_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/v2/database"
)

// The statements of a file that runs out of a transaction, on PostgreSQL.
const (
	takePostgres   = "SELECT CAST(pg_try_advisory_lock(4282021136) AS INTEGER)"
	boundAlone     = "SET lock_timeout = '5s'; SET statement_timeout = 0"
	unboundAlone   = "SET lock_timeout = 0; SET statement_timeout = 0"
	countMigration = "SELECT count(*) FROM migrations WHERE name = $1"
	makeIndex      = "-- orbel:no-transaction\nCREATE INDEX a_id ON a (id)"
)

func TestAMarkedFileRunsUnderTheLockOutOfATransaction(t *testing.T) {
	sent := []string{}
	db := hooked(t, onMySQL(func(query string) { sent = append(sent, query) }))
	applied, err := database.Migrate(t.Context(), as(db, database.Postgres), markedFile(t, makeIndex))

	last := strings.Join(sent[max(len(sent)-5, 0):], "\n")
	want := strings.Join([]string{
		takePostgres, countMigration, boundAlone, makeIndex, strings.Replace(insertMigration, "?, ?", "$1, $2", 1),
	}, "\n")

	if len(applied) != 2 || err != nil || last != want {
		t.Errorf("Migrate = %v, %v, sent last\n%s\nwant\n%s", applied, err, last, want)
	}
}

func TestTheMarkOnlyCountsOnPostgreSQLAndOnTheFirstLine(t *testing.T) {
	t.Run("on MySQL", markIgnored(database.MySQL, makeIndex))
	t.Run("on the second line", markIgnored(database.Postgres, "\n"+makeIndex))
	t.Run("after a space", markIgnored(database.Postgres, " "+makeIndex))
}

// markIgnored fails the test unless Migrate runs the statements as those of any file.
func markIgnored(dialect database.Dialect, statements string) func(*testing.T) {
	return func(t *testing.T) {
		isAlone := false
		db := hooked(t, onMySQL(func(query string) { isAlone = isAlone || strings.HasPrefix(query, "SET lock_timeout") }))

		applied, err := database.Migrate(t.Context(), as(db, dialect), markedFile(t, statements))
		if len(applied) != 2 || err != nil || isAlone {
			t.Errorf("Migrate = %v, %v, out of a transaction: %t, want both files in one", applied, err, isAlone)
		}
	}
}

func TestAnIndexMadeOnlineWaitsWithoutALimit(t *testing.T) {
	for _, statement := range []string{
		"CREATE INDEX CONCURRENTLY a_id ON a (id)",
		"-- why\n/* or\nhow */ create unique index\nconcurrently a_id ON a",
		"DROP INDEX CONCURRENTLY a_id",
		"REINDEX TABLE CONCURRENTLY a",
		"REINDEX (VERBOSE) INDEX CONCURRENTLY a_id",
		"CREATE INDEX /* a long one */ CONCURRENTLY a_id ON a (id)",
		"REINDEX (CONCURRENTLY) TABLE a",
		"REINDEX (CONCURRENTLY TRUE, VERBOSE) TABLE a",
		"REINDEX (VERBOSE, CONCURRENTLY) INDEX a_id",
	} {
		runsWith(t, unboundAlone, statement)
	}
}

func TestAnyOtherMarkedStatementWaitsFiveSeconds(t *testing.T) {
	for _, statement := range []string{
		"REINDEX (CONCURRENTLY FALSE) TABLE a",
		"REINDEX TABLE a",
		"REINDEX (VERBOSE /* not CONCURRENTLY) */) TABLE a",
		"REINDEX (VERBOSE /* ) INDEX CONCURRENTLY */) TABLE a",
		"/* a */ ALTER TABLE a ADD b TEXT DEFAULT '*/ DROP INDEX CONCURRENTLY x'",
		"/* a */ ALTER TABLE a ADD b INTEGER /* or /* b */ DROP INDEX CONCURRENTLY x */",
		"/* a /* b */ DROP INDEX CONCURRENTLY x */ ALTER TABLE a ADD b INTEGER",
		"CREATE INDEX a_id ON a (id)",
		"-- CREATE INDEX CONCURRENTLY\nALTER TABLE a ADD b INTEGER",
		"ALTER TABLE a ADD b TEXT DEFAULT 'DROP INDEX CONCURRENTLY x'",
	} {
		runsWith(t, boundAlone, statement)
	}
}

// runsWith fails the test unless the session of a marked file with the statement gets the limits.
func runsWith(t *testing.T, limits, statement string) {
	t.Helper()

	sent := []string{}
	db := hooked(t, onMySQL(func(query string) { sent = append(sent, query) }))
	_, err := database.Migrate(t.Context(), as(db, database.Postgres),
		markedFile(t, "-- orbel:no-transaction\n"+statement))

	if !slices.Contains(sent, limits) {
		t.Errorf("the session of %q ran %q, %v, want %q", statement, sent, err, limits)
	}
}

func TestAMarkedFileThatFailsTellsToUndoWhatItLeft(t *testing.T) {
	broken := "-- orbel:no-transaction\r\nCREATE INDEX a_id ON nowhere (id)"
	db := hooked(t, onMySQL(func(string) {}))
	applied, err := database.Migrate(t.Context(), as(db, database.Postgres), markedFile(t, broken))

	if len(applied) != 1 || err == nil || !strings.HasPrefix(err.Error(), "0002_index.sql: ") ||
		!strings.HasSuffix(err.Error(), "such as an invalid index, before migrating again)") {
		t.Errorf("Migrate = %v, %v, want the second file failed, and what to undo", applied, err)
	}
}

func TestAMarkedFileDoesNotRunWithoutItsLockOrItsLimits(t *testing.T) {
	t.Run("its lock", markedFileRefused(takePostgres, 1))
	// The first file counts its row too.
	t.Run("its row", markedFileRefused(countMigration, 2))
	t.Run("its limits", markedFileRefused(boundAlone, 1))
}

// markedFileRefused fails the test unless a marked file, whose statement is refused that time, does not apply.
func markedFileRefused(statement string, time int) func(*testing.T) {
	return func(t *testing.T) {
		db := hooked(t, refusedOnTurn(statement, time))

		applied, err := database.Migrate(t.Context(), as(db, database.Postgres), markedFile(t, makeIndex))
		if got := fmt.Sprint(applied, " ", err); got != "[0001_table.sql] 0002_index.sql: refused" {
			t.Errorf("Migrate = %s, want the second file refused", got)
		}
	}
}

// refusedOnTurn refuses the statement that time, and grants the lock to the others.
func refusedOnTurn(statement string, time int) func(query string) (string, error) {
	granted := onMySQL(func(string) {})

	return func(query string) (string, error) {
		if query == statement {
			time--
		}

		if query == statement && time == 0 {
			return "", errRefused
		}

		return granted(query)
	}
}

func TestAMarkedFileThatAnotherRunAppliedMeanwhileIsSkipped(t *testing.T) {
	path, dir := filepath.Join(t.TempDir(), "app.sqlite"), markedFile(t, makeIndex)
	other := hookedAt(t, path, refusingNothing)
	granted := onMySQL(func(string) {})
	first := ""
	meet := once(takePostgres, func() { first = migrate(t, other, dir) })
	db := hookedAt(t, path, func(query string) (string, error) {
		_, _ = meet(query)

		return granted(query)
	})

	applied, err := database.Migrate(t.Context(), as(db, database.Postgres), dir)
	if first != "[0002_index.sql] <nil>" || len(applied) != 1 || err != nil {
		t.Errorf("Migrate = %v, %v while another run gave %s, want the file skipped", applied, err, first)
	}
}

// markedFile is a folder of two migrations: a table, then the statements.
func markedFile(t *testing.T, statements string) string {
	t.Helper()

	dir := t.TempDir()
	writeAll(t, dir, map[string]string{"0001_table.sql": "CREATE TABLE a (id INTEGER)", "0002_index.sql": statements})

	return dir
}
