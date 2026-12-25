package servers_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/v3/database"
)

// sessionQueries give the id of a connection, and end the one of an id.
var sessionQueries = map[string][2]string{
	"postgres": {"SELECT pg_backend_pid()", "SELECT pg_terminate_backend(%d)"},
	"mysql":    {"SELECT CONNECTION_ID()", "KILL %d"},
}

// noWait makes a transaction give up at once, or after a second, on a lock that another one holds.
var noWait = map[string]string{
	"postgres": "SET LOCAL lock_timeout = '100ms'", "mysql": "SET SESSION innodb_lock_wait_timeout = 1",
}

func TestAConnectionThatTheServerEndsIsLost(t *testing.T) {
	db := server(t)
	queries := sessionQueries[db.Dialect.Name()]
	tx := begin(t, db)

	var id int
	if err := tx.QueryRowContext(t.Context(), queries[0]).Scan(&id); err != nil {
		t.Fatal(err)
	}

	execute(t, db, fmt.Sprintf(queries[1], id))

	if _, err := tx.ExecContext(t.Context(), "SELECT 1"); !db.Dialect.IsLost(err) || db.IsBusy(err) {
		t.Errorf("the error of an ended connection = %v, want a lost one", err)
	}
}

func TestALockThatIsHeldForTooLongIsBusy(t *testing.T) {
	db := serverDB(t)
	holder, waiter := begin(t, db), begin(t, db)

	execute(t, holder, "INSERT INTO products (name) VALUES ('Jazz')")
	execute(t, waiter, noWait[db.Dialect.Name()])

	_, err := waiter.ExecContext(t.Context(), "INSERT INTO products (name) VALUES ('Jazz')")
	if !db.IsBusy(err) || db.Dialect.IsLost(err) {
		t.Errorf("the error of a held lock = %v, want a busy database", err)
	}
}

func TestTheServerStopsAStatementPastItsTimeout(t *testing.T) {
	dialect := server(t).Dialect

	db, err := database.Open(t.Context(), os.Getenv("DATABASE_URL"), database.StatementTimeout(time.Second))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	start := time.Now()
	_, err = db.ExecContext(t.Context(), slowQuery[dialect.Name()])

	if waited := time.Since(start); !db.IsBusy(err) || waited > 3*time.Second {
		t.Errorf("a query of 5s with a timeout of 1s = %v after %s, want a busy database", err, waited)
	}
}

// slowQuery takes 5 seconds or more. MySQL ends SLEEP without an error, so it counts pairs of rows instead.
var slowQuery = map[string]string{
	"postgres": "SELECT pg_sleep(5)",
	"mysql": "SELECT COUNT(*) FROM information_schema.COLLATIONS a, information_schema.COLLATIONS b, " +
		"information_schema.COLLATIONS c, information_schema.COLLATIONS d WHERE a.ID + b.ID + c.ID > d.ID",
}

// begin starts a transaction that the end of the test undoes.
func begin(t *testing.T, db *database.DB) *sql.Tx {
	t.Helper()

	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = tx.Rollback() })

	return tx
}

// execute runs a statement, and stops the test on an error.
func execute(t *testing.T, on interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}, statement string,
) {
	t.Helper()

	if _, err := on.ExecContext(t.Context(), statement); err != nil {
		t.Fatal(err)
	}
}
