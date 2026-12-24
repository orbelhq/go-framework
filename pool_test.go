package orbel_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	orbel "github.com/orbelhq/go-framework/v2"
)

func TestNewLimitsThePoolOfTheDatabaseTo25ByDefault(t *testing.T) {
	keepsAtMost(t, 0, 25)
}

func TestNewLimitsThePoolOfTheDatabaseToDatabaseMaxConnections(t *testing.T) {
	keepsAtMost(t, 2, 2)
}

func TestThePoolKeepsEveryConnectionReady(t *testing.T) {
	keepsReady(t, 3)
	keepsReady(t, 5)
}

func TestAQueryWaitsForAFreeConnectionUntilItsContextEnds(t *testing.T) {
	synctest.Test(t, waitsForTheOnlyConnection)
}

func TestThePoolClosesAConnectionUnusedFor5Minutes(t *testing.T) {
	synctest.Test(t, closesAnIdleConnection)
}

func TestThePoolClosesAConnectionOpenFor30Minutes(t *testing.T) {
	synctest.Test(t, closesAnOldConnection)
}

func TestNewStopsWhenTheDatabaseDoesNotAnswerIn10Seconds(t *testing.T) {
	synctest.Test(t, givesUpOnASilentDatabase)
}

func TestLoadConfigRefusesAPoolWithoutAConnection(t *testing.T) {
	for _, setting := range []wrongSetting{
		{"DATABASE_MAX_CONNECTIONS", "0", "orbel: DATABASE_MAX_CONNECTIONS is a number of 1 or more, not 0"},
		{"DATABASE_MAX_CONNECTIONS", "-3", "orbel: DATABASE_MAX_CONNECTIONS is a number of 1 or more, not -3"},
		{"DATABASE_MAX_CONNECTIONS", "many", `config: DATABASE_MAX_CONNECTIONS must be an integer, not "many"`},
	} {
		t.Run(setting.value, setting.refused)
	}
}

// waitsForTheOnlyConnection fails the test unless a query waits while the only connection is held, then runs.
func waitsForTheOnlyConnection(t *testing.T) {
	db := pooled(t, 1)
	held := heldConnection(t, db)

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	if err := db.PingContext(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a query while the only connection is held = %v, want %v", err, context.DeadlineExceeded)
	}

	if err := errors.Join(held.Close(), db.PingContext(t.Context())); err != nil {
		t.Errorf("a query once the connection is free = %v, want nil", err)
	}
}

// closesAnIdleConnection fails the test unless a connection is closed once it is unused for 5 minutes, not before.
func closesAnIdleConnection(t *testing.T) {
	db := pooled(t, 1)
	closed(t, heldConnection(t, db))

	early := idleClosedAfter(db, 5*time.Minute-time.Second)
	late := idleClosedAfter(db, 2*time.Second)

	if early != 0 || late != 1 {
		t.Errorf("connections closed as idle = %d before 5 minutes and %d after, want 0 and 1", early, late)
	}
}

// closesAnOldConnection fails the test unless a connection is closed once it is released after 30 minutes open, not
// before.
func closesAnOldConnection(t *testing.T) {
	db := pooled(t, 1)

	early := oldClosedAfter(t, db, 30*time.Minute-time.Second)
	late := oldClosedAfter(t, db, 2*time.Second)

	if early != 0 || late != 1 {
		t.Errorf("connections closed as old = %d before 30 minutes and %d after, want 0 and 1", early, late)
	}
}

// idleClosedAfter is how many connections the pool has closed as idle once the time has passed.
func idleClosedAfter(db *sql.DB, wait time.Duration) int64 {
	time.Sleep(wait)
	synctest.Wait()

	return db.Stats().MaxIdleTimeClosed
}

// oldClosedAfter is how many connections the pool has closed as old once one is held for the time, then released.
func oldClosedAfter(t *testing.T, db *sql.DB, hold time.Duration) int64 {
	t.Helper()

	held := heldConnection(t, db)
	time.Sleep(hold)
	closed(t, held)

	return db.Stats().MaxLifetimeClosed
}

// givesUpOnASilentDatabase fails the test unless New gives up on a database that never answers after 10 seconds.
func givesUpOnASilentDatabase(t *testing.T) {
	t.Chdir(t.TempDir())

	start := time.Now()
	app, err := orbel.New(orbel.Config{DatabaseURL: "postgres://localhost/shop"}, empty)

	if !strings.Contains(fmt.Sprint(err), "does not answer") {
		t.Errorf("New() = %v, %v, want the error of a silent database", app, err)
	}

	if waited := time.Since(start); waited != 10*time.Second {
		t.Errorf("New() gave up after %s, want 10s", waited)
	}
}

// keepsReady fails the test unless a pool of n connections keeps all n ready once they are released.
func keepsReady(t *testing.T, n int) {
	t.Helper()

	db := pooled(t, n)

	for _, conn := range heldConnections(t, db, n) {
		closed(t, conn)
	}

	if idle := db.Stats().Idle; idle != n {
		t.Errorf("idle connections of a pool of %d = %d, want %d", n, idle, n)
	}
}

// keepsAtMost fails the test unless the API keeps at most want connections open, given DATABASE_MAX_CONNECTIONS.
func keepsAtMost(t *testing.T, limit, want int) {
	t.Helper()

	if got := pooled(t, limit).Stats().MaxOpenConnections; got != want {
		t.Errorf("MaxOpenConnections = %d, want %d", got, want)
	}
}

// pooled is the database of an API of at most that many connections, the default for 0.
func pooled(t *testing.T, limit int) *sql.DB {
	t.Helper()

	return built(t, empty, func(cfg *orbel.Config) { cfg.DatabaseMaxConnections = limit }).DB().DB
}

// heldConnection takes a connection of the pool until the test ends or it is closed.
func heldConnection(t *testing.T, db *sql.DB) *sql.Conn {
	t.Helper()

	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return conn
}

// heldConnections takes n connections of the pool at once.
func heldConnections(t *testing.T, db *sql.DB, n int) []*sql.Conn {
	t.Helper()

	held := make([]*sql.Conn, n)
	for i := range held {
		held[i] = heldConnection(t, db)
	}

	return held
}

// closed gives a held connection back to the pool.
func closed(t *testing.T, conn *sql.Conn) {
	t.Helper()

	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
}

// silentDriver stands for the PostgreSQL driver of a server that never answers: each connection waits for the end of
// its context.
type silentDriver struct{}

func init() {
	sql.Register("pgx", silentDriver{})
}

// Open is never called: database/sql connects through OpenConnector.
func (silentDriver) Open(string) (driver.Conn, error) {
	return nil, driver.ErrSkip
}

// OpenConnector gives the connector that never answers.
func (silentDriver) OpenConnector(string) (driver.Connector, error) {
	return silentConnector{}, nil
}

// silentConnector connects to a server that never answers.
type silentConnector struct{}

// Connect waits for the end of the context.
func (silentConnector) Connect(ctx context.Context) (driver.Conn, error) {
	<-ctx.Done()

	return nil, ctx.Err()
}

// Driver is the silent driver.
func (silentConnector) Driver() driver.Driver {
	return silentDriver{}
}

func TestNewRefusesANegativeDatabaseTimeout(t *testing.T) {
	broken := brokenConfig{"", func(cfg *orbel.Config) { cfg.DatabaseTimeout = -time.Second },
		"orbel: DatabaseTimeout must not be negative: -1s"}

	t.Run("-1s", broken.refused)
}

func TestDatabaseTimeoutIsSecondsOfZeroOrMore(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DATABASE_TIMEOUT", "0")

	if cfg := loaded(t); cfg.DatabaseTimeout != 0 {
		t.Errorf("DATABASE_TIMEOUT=0 = %s, want no limit", cfg.DatabaseTimeout)
	}

	t.Setenv("DATABASE_TIMEOUT", "-1")

	if _, err := orbel.LoadConfig(".env"); err == nil || !strings.Contains(err.Error(), "DATABASE_TIMEOUT") {
		t.Errorf("DATABASE_TIMEOUT=-1 = %v, want a mistake", err)
	}
}
