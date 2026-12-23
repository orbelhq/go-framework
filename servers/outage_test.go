package servers_test

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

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
