package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"sync/atomic"
	"testing"
)

var errDown = errors.New("connection refused")

// fakeDriver stands for the driver of a server: its source is up or down.
type fakeDriver struct{}

func init() {
	sql.Register("fake", fakeDriver{})
}

// Open is never called: database/sql connects through OpenConnector.
func (fakeDriver) Open(string) (driver.Conn, error) {
	return nil, driver.ErrSkip
}

func (fakeDriver) OpenConnector(source string) (driver.Connector, error) {
	return fakeConnector(source), nil
}

// fakeConnector connects to its server when it is up.
type fakeConnector string

func (c fakeConnector) Connect(context.Context) (driver.Conn, error) {
	if c == "up" {
		return fakeConnection{}, nil
	}

	if c == "locked" && lockedAttempts.Add(-1) >= 0 {
		return nil, lockedError{}
	}

	if c == "locked" {
		return fakeConnection{}, nil
	}

	return nil, errDown
}

func (fakeConnector) Driver() driver.Driver { return fakeDriver{} }

// fakeConnection is an open connection that runs nothing.
type fakeConnection struct{ driver.Conn }

func (fakeConnection) Close() error { return nil }

// lockedAttempts is how many times the locked source still refuses.
var lockedAttempts atomic.Int32

// lockedError is the SQLITE_BUSY of a new file that other processes open too.
type lockedError struct{}

func (lockedError) Error() string { return "database is locked" }
func (lockedError) Code() int     { return 5 }

func TestANewFileThatOthersOpenTooIsAskedForAgain(t *testing.T) {
	lockedAttempts.Store(3)

	db, err := connect(t.Context(), "fake", "locked")
	if err != nil {
		t.Fatalf("connect = %v, want no error", err)
	}

	ended, cancel := context.WithCancel(t.Context())
	cancel()
	lockedAttempts.Store(3)
	db.SetMaxIdleConns(0)

	if err := errors.Join(firstAnswer(ended, db), db.Close()); err == nil {
		t.Error("a call that ended still waits for the file")
	}
}

func TestAServerThatIsUpOpensItsConnection(t *testing.T) {
	if err := connectTo(t, "up"); err != nil {
		t.Errorf("a server that is up = %v, want no error", err)
	}
}

func TestAServerThatIsDownIsBusy(t *testing.T) {
	db := &DB{DB: nil, Dialect: MySQL}

	if err := connectTo(t, "down"); !errors.Is(err, errDown) || err.Error() != errDown.Error() || !db.IsBusy(err) {
		t.Errorf("a server that is down = %v, want the error of a busy database", err)
	}

	if db.IsBusy(errDown) {
		t.Error("the error of another service is that of a busy database")
	}
}

// connectTo is the error of a connection to the fake server.
func connectTo(t *testing.T, source string) error {
	t.Helper()

	db, err := openPool("fake", source)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	return db.PingContext(t.Context())
}
