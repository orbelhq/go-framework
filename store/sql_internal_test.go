package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"

	"github.com/orbelhq/go-framework/database"

	_ "modernc.org/sqlite"
)

func TestPostgreSQLNumbersThePlaceholders(t *testing.T) {
	statement := "UPDATE users SET name = ? WHERE id = ?"

	numbered := "UPDATE users SET name = $1 WHERE id = $2"

	if got := (sqlTable{dialect: database.Postgres}).placeholders(statement); got != numbered {
		t.Errorf("postgres = %q", got)
	}

	if got := (sqlTable{dialect: database.MySQL}).placeholders(statement); got != statement {
		t.Errorf("mysql = %q", got)
	}
}

func TestScanRowsReportsRowsAlreadyClosed(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	rows, err := db.QueryContext(t.Context(), "SELECT 1")
	if err != nil {
		t.Fatal(err)
	}

	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := scanRows(rows); err == nil {
		t.Error("scanRows read rows already closed")
	}
}

func TestScanRowsReportsAValueItCannotScan(t *testing.T) {
	db := sql.OpenDB(shiftingConnector{})
	t.Cleanup(func() { _ = db.Close() })

	if _, err := (sqlTable{db: db, dialect: database.SQLite}).query(t.Context(), "SELECT"); err == nil {
		t.Error("query scanned a row of more columns than it announced")
	}
}

// shiftingConnector opens a database whose rows announce one column, then hold two: a broken driver.
type shiftingConnector struct{}

func (shiftingConnector) Connect(context.Context) (driver.Conn, error) { return shiftingConn{}, nil }
func (shiftingConnector) Driver() driver.Driver                        { return nil }

type shiftingConn struct{}

func (shiftingConn) Prepare(string) (driver.Stmt, error) { return shiftingStmt{}, nil }
func (shiftingConn) Close() error                        { return nil }
func (shiftingConn) Begin() (driver.Tx, error)           { return nil, errors.ErrUnsupported }

type shiftingStmt struct{}

func (shiftingStmt) Close() error                               { return nil }
func (shiftingStmt) NumInput() int                              { return -1 }
func (shiftingStmt) Exec([]driver.Value) (driver.Result, error) { return nil, errors.ErrUnsupported }
func (shiftingStmt) Query([]driver.Value) (driver.Rows, error)  { return &shiftingRows{}, nil }

type shiftingRows struct {
	asked int
}

func (r *shiftingRows) Columns() []string {
	r.asked++

	return []string{"id", "name"}[:min(r.asked, 2)]
}

func (r *shiftingRows) Close() error { return nil }

func (r *shiftingRows) Next(dest []driver.Value) error {
	for i := range dest {
		dest[i] = int64(i)
	}

	return nil
}
