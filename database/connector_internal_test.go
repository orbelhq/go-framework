package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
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
	switch c {
	case "up":
		return fakeConnection{}, nil
	case "limitfails":
		return fakeConnection{failsLimit: true}, nil
	case "locked":
		return lockedConnect()
	default:
		return nil, errDown
	}
}

// frozenConnector connects to a server that never answers.
type frozenConnector struct{ fakeConnector }

func (frozenConnector) Connect(ctx context.Context) (driver.Conn, error) {
	<-ctx.Done()

	return nil, ctx.Err()
}

// lockedConnect refuses while the locked file still has attempts to give, then opens.
func lockedConnect() (driver.Conn, error) {
	if lockedAttempts.Add(-1) >= 0 {
		return nil, lockedError{}
	}

	return fakeConnection{}, nil
}

func (fakeConnector) Driver() driver.Driver { return fakeDriver{} }

// ranLimits are the limit statements that the connections ran, for the test of the limit of a connection.
var ranLimits []string

// errLimit is the error of a connection that cannot run its limit statement.
var errLimit = errors.New("cannot set the limit")

// fakeConnection is an open connection that records the limit statement it runs, and fails it when failsLimit.
type fakeConnection struct {
	driver.Conn
	failsLimit bool
}

func (fakeConnection) Close() error { return nil }

func (c fakeConnection) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	if c.failsLimit {
		return nil, errLimit
	}

	ranLimits = append(ranLimits, query)

	return driver.ResultNoRows, nil
}

// lockedAttempts is how many times the locked source still refuses.
var lockedAttempts atomic.Int32

// lockedError is the SQLITE_BUSY of a new file that other processes open too.
type lockedError struct{}

func (lockedError) Error() string { return "database is locked" }
func (lockedError) Code() int     { return 5 }

func TestANewFileThatOthersOpenTooIsAskedForAgain(t *testing.T) {
	lockedAttempts.Store(3)

	db, err := connect(t.Context(), "fake", "locked", "")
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

func TestEveryConnectionRunsTheLimit(t *testing.T) {
	ranLimits = nil
	const limit = "SET statement_timeout = 30000"

	db, err := connect(t.Context(), "fake", "up", limit)
	if err != nil {
		t.Fatalf("connect = %v, want no error", err)
	}

	defer func() { _ = db.Close() }()

	if !slices.Contains(ranLimits, limit) {
		t.Errorf("the connections ran %v, want the limit %q on each", ranLimits, limit)
	}
}

func TestAConnectionThatCannotRunItsLimitIsNotUsed(t *testing.T) {
	db, err := connect(t.Context(), "fake", "limitfails", "SET statement_timeout = 30000")
	if db != nil {
		_ = db.Close()
	}

	if !errors.Is(err, errLimit) || !(&DB{DB: nil, Dialect: MySQL}).IsBusy(err) {
		t.Errorf("connect = %v, want the error of a busy database, whose limit cannot be set", err)
	}
}

func TestAConnectionToAFrozenServerIsGivenUpAfter10Seconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()

		_, err := connector{servers: &servers{}, Connector: frozenConnector{}, setup: nil}.Connect(t.Context())
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != connectWait {
			t.Errorf("a frozen server = %v after %s, want it given up after %s", err, time.Since(start), connectWait)
		}
	})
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

	db, err := openPool("fake", source, connector{servers: &servers{isMain: true}})
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	return db.PingContext(t.Context())
}
