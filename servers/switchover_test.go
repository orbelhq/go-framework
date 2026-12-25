package servers_test

import (
	"context"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/v2/database"
)

// stopWrites makes the session of PostgreSQL, or the server of MySQL, refuse the writes, and takeWrites ends it.
var (
	stopWrites = map[string]string{
		"postgres": "SET SESSION CHARACTERISTICS AS TRANSACTION READ ONLY", "mysql": "SET GLOBAL read_only = ON",
	}
	takeWrites = map[string]string{"postgres": "SELECT 1", "mysql": "SET GLOBAL read_only = OFF"}
)

// pooledServer is the server, with its products, through a pool of one connection.
func pooledServer(t *testing.T) *database.DB {
	t.Helper()

	serverDB(t)

	db, err := database.Open(t.Context(), os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}

	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	return db
}

// writer is the server through a user whose writes stop with the others: on MySQL, the one of DATABASE_URL may write to
// a server that only reads.
func writer(t *testing.T, admin *database.DB) *database.DB {
	t.Helper()

	if admin.Dialect == database.Postgres {
		return admin
	}

	execute(t, admin, "CREATE USER IF NOT EXISTS writer IDENTIFIED BY 'orbel'")
	execute(t, admin, "GRANT INSERT ON products TO writer")

	address, err := url.Parse(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}

	address.User = url.UserPassword("writer", "orbel")

	return openServer(t, address.String())
}

func TestAWriteThatTheServerRefusesOpensAnotherConnection(t *testing.T) {
	admin := pooledServer(t)
	db, name := writer(t, admin), admin.Dialect.Name()

	t.Cleanup(func() { _, _ = admin.ExecContext(context.WithoutCancel(t.Context()), takeWrites[name]) })
	execute(t, admin, stopWrites[name])

	_, refused := db.ExecContext(t.Context(), "INSERT INTO products (name) VALUES ('Jazz')")

	execute(t, admin, takeWrites[name])

	if _, err := db.ExecContext(t.Context(), "INSERT INTO products (name) VALUES ('Jazz')"); err != nil ||
		!db.IsBusy(refused) {
		t.Errorf("the writes = %v, then %v, want a busy database, then none", refused, err)
	}
}

func TestTheServerSaysWhetherItOnlyReads(t *testing.T) {
	db := pooledServer(t)

	if onlyReads, err := db.OnlyReads(t.Context()); onlyReads || err != nil {
		t.Errorf("OnlyReads = %t, %v, want a server that takes writes", onlyReads, err)
	}
}

// sleep takes 20 seconds, and running counts the statements that sleep.
var (
	sleep   = map[string]string{"postgres": "SELECT pg_sleep(20)", "mysql": "SELECT SLEEP(20)"}
	running = map[string]string{
		"postgres": "SELECT COUNT(*) FROM pg_stat_activity WHERE state = 'active' AND query = 'SELECT pg_sleep(20)'",
		"mysql":    "SELECT COUNT(*) FROM information_schema.PROCESSLIST WHERE INFO = 'SELECT SLEEP(20)'",
	}
)

func TestAStatementEndsOnTheServerWithItsContext(t *testing.T) {
	db := pooledServer(t)
	name := db.Dialect.Name()

	ctx, stop := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer stop()

	_, sleepErr := db.ExecContext(ctx, sleep[name])

	var left int

	err := db.QueryRowContext(t.Context(), running[name]).Scan(&left)
	if sleepErr == nil || err != nil || left != 0 {
		t.Errorf("the sleep = %v; %d still run, %v, want none", sleepErr, left, err)
	}
}

// newType changes the type of the name of a product.
var newType = map[string]string{
	"postgres": "ALTER TABLE products ALTER COLUMN name TYPE CHARACTER VARYING(200)",
	"mysql":    "ALTER TABLE products MODIFY name VARCHAR(200)",
}

func TestAPreparedReadPassesAfterAChangeOfItsColumn(t *testing.T) {
	db := pooledServer(t)
	execute(t, db, "INSERT INTO products (name) VALUES ('Jazz')")

	read, err := db.PrepareContext(t.Context(), "SELECT name FROM products WHERE name = 'Jazz'")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = read.Close() })

	var name string

	before := read.QueryRowContext(t.Context()).Scan(&name)

	execute(t, db, newType[db.Dialect.Name()])

	if after := read.QueryRowContext(t.Context()).Scan(&name); before != nil || after != nil {
		t.Errorf("the reads = %v, then %v with the new type, want no error", before, after)
	}
}

func TestAReadPassesAfterAChangeOfItsColumn(t *testing.T) {
	db := pooledServer(t)
	execute(t, db, "INSERT INTO products (name) VALUES ('Jazz')")

	var name string

	read := func() error {
		return db.QueryRowContext(t.Context(), "SELECT name FROM products WHERE name = 'Jazz'").Scan(&name)
	}

	before := read()

	execute(t, db, newType[db.Dialect.Name()])

	if after := read(); before != nil || after != nil {
		t.Errorf("the reads = %v, then %v with the new type, want no error", before, after)
	}
}
