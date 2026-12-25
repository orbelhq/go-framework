package orbel

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/v3/store"
)

// serverDriver stands for the MySQL driver: every host answers but the one named down, and each connection keeps the
// statements that it runs under its host.
type serverDriver struct {
	mutex sync.Mutex
	ran   map[string][]string
}

var servers = &serverDriver{ran: map[string][]string{}}

func init() {
	sql.Register("mysql", servers)
}

// Open is never called: database/sql connects through OpenConnector.
func (d *serverDriver) Open(string) (driver.Conn, error) {
	return nil, driver.ErrSkip
}

// OpenConnector gives the connector of the host of a source such as tcp(main:3306)/shop.
func (d *serverDriver) OpenConnector(source string) (driver.Connector, error) {
	host, _, _ := strings.Cut(source[strings.Index(source, "(")+1:], ":")

	return serverConnector{host}, nil
}

// first are the first n statements that ran on the host.
func (d *serverDriver) first(host string, n int) []string {
	d.mutex.Lock()
	defer d.mutex.Unlock()

	return slices.Clone(d.ran[host][:n])
}

// serverConnector connects to a host.
type serverConnector struct{ host string }

func (c serverConnector) Driver() driver.Driver { return servers }

func (c serverConnector) Connect(context.Context) (driver.Conn, error) {
	if c.host == "down" {
		return nil, errors.New("connection refused")
	}

	return serverConnection{host: c.host}, nil
}

// serverConnection is a connection to a host.
type serverConnection struct {
	driver.Conn
	host string
}

func (serverConnection) Close() error { return nil }

func (c serverConnection) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	servers.mutex.Lock()
	defer servers.mutex.Unlock()

	servers.ran[c.host] = append(servers.ran[c.host], query)

	return driver.ResultNoRows, nil
}

// Report is what the routes of these tests read.
type Report struct {
	ID int `json:"id"`
}

// demoted tells that the host named primary became a replica.
var demoted atomic.Bool

// QueryContext answers whether the host only reads.
func (c serverConnection) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return &hostState{onlyReads: c.host == "primary" && demoted.Load()}, nil
}

// hostState is a row that tells whether a host only reads.
type hostState struct{ onlyReads, isRead bool }

func (*hostState) Columns() []string { return []string{"only_reads"} }
func (*hostState) Close() error      { return nil }

func (h *hostState) Next(into []driver.Value) error {
	if h.isRead {
		return io.EOF
	}

	h.isRead, into[0] = true, h.onlyReads

	return nil
}

// reportRoutes are the routes of an API that reads its reports in the replica.
func reportRoutes(app *App) {
	reports := store.NewTable[Report](app.Storage().Replica())
	first := func(r *Request, _ None) (Report, error) { return reports.Find(r.Context(), 1) }

	app.Version(1, Routes{Get("/report", first)})
}

// replicated is the API of the reports, on the host main and with that replica.
func replicated(t *testing.T, replica string) *App {
	t.Helper()

	app, err := New(Config{
		DatabaseURL: "mysql://main/shop", DatabaseReadURL: replica, DatabaseTimeout: 2 * time.Second,
		DatabaseMaxConnections: 3, CachePath: filepath.Join(t.TempDir(), "cache"), Logger: slog.New(slog.DiscardHandler),
	}, reportRoutes)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = app.Close() })

	return app
}

// statusOf is the status that the API answers to a GET.
func statusOf(t *testing.T, app *App, path string) int {
	t.Helper()

	recorder := httptest.NewRecorder()
	app.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))

	return recorder.Code
}

func TestAReplicaThatIsDownStopsOnlyWhatReadsIt(t *testing.T) {
	app := replicated(t, "mysql://down/shop")

	if ready, reports := statusOf(t, app, "/ready"), statusOf(t, app, "/v1/report"); ready != 200 || reports != 503 {
		t.Errorf("/ready answers %d and /v1/report %d, want 200 and 503", ready, reports)
	}
}

func TestTheLogTellsThatTheReplicaDoesNotAnswer(t *testing.T) {
	const warning = `level=WARN msg="the replica does not answer" error="the replica of DATABASE_READ_URL: ` +
		`connection refused"`

	for replica, isDown := range map[string]bool{"mysql://down/shop": true, "mysql://copy/shop": false, "": false} {
		var log bytes.Buffer

		app := replicated(t, replica)
		app.config.Logger = slog.New(slog.NewTextHandler(&log, nil))
		app.config.Address = "127.0.0.1:0"

		ctx, stop := context.WithTimeout(t.Context(), 50*time.Millisecond)
		err := app.Run(ctx)

		stop()

		if err != nil || strings.Contains(log.String(), warning) != isDown {
			t.Errorf("Run with the replica %q = %v, log %s, want the warning: %t", replica, err, log.String(), isDown)
		}
	}
}

func TestTheErrorOfAReplicaTellsItsRole(t *testing.T) {
	var log bytes.Buffer

	app := replicated(t, "mysql://down/shop")
	app.config.Logger = slog.New(slog.NewTextHandler(&log, nil))
	statusOf(t, app, "/v1/report")

	if !strings.Contains(log.String(), "the replica of DATABASE_READ_URL: connection refused") {
		t.Errorf("log = %s, want the role of the server", log.String())
	}
}

func TestAReplicaHasTheLimitsOfTheDatabaseAndOnlyReads(t *testing.T) {
	app := replicated(t, "mysql://copy/shop")

	if err := app.ReplicaDB().PingContext(t.Context()); err != nil {
		t.Fatal(err)
	}

	want := []string{servers.first("main", 1)[0], "SET SESSION TRANSACTION READ ONLY"}
	if ran := servers.first("copy", 2); !slices.Equal(ran, want) {
		t.Errorf("a connection to the replica runs %q, want %q", ran, want)
	}

	if most := app.ReplicaDB().Stats().MaxOpenConnections; most != 3 {
		t.Errorf("the replica keeps at most %d connections, want 3", most)
	}

	if err := errors.Join(app.Close(), app.replica.PingContext(t.Context())); err == nil {
		t.Error("the replica is still open once the API is closed")
	}
}

func TestAWrongReplicaStopsTheStart(t *testing.T) {
	app, err := New(Config{DatabaseURL: "mysql://main/shop", DatabaseReadURL: "postgres://copy/shop"}, func(*App) {})

	if app != nil || err == nil || !strings.Contains(err.Error(), "DATABASE_READ_URL") {
		t.Errorf("New() = %v, %v, want the error of DATABASE_READ_URL", app, err)
	}
}
