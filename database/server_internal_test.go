package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// server stands for a PostgreSQL or a MySQL server.
type server struct {
	mutex    sync.Mutex
	name     string
	readOnly bool
	// opened is the id of the last connection that asked where it runs.
	opened int
	// failures are the errors of the next statements, then none.
	failures []error
	// ran are the statements that it ran, but whereAmI.
	ran []string
	// plain statements have no context, as those of an old driver.
	plain bool
}

// answer is the error of a statement that the server receives.
func (s *server) answer(statement string) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	s.ran = append(s.ran, statement)
	if len(s.failures) == 0 {
		return nil
	}

	failure := s.failures[0]
	s.failures = s.failures[1:]

	return failure
}

// place is the answer to whereAmI, or the error of a server without a name.
func (s *server) place() (driver.Rows, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	if s.name == "" {
		return nil, errDown
	}

	s.opened++

	return &row{values: []driver.Value{[]byte(s.name), []byte(strconv.Itoa(s.opened))}}, nil
}

// cluster gives its connections one after the other: the last server takes all those that follow.
type cluster struct {
	mutex   sync.Mutex
	servers []*server
}

func (c *cluster) Driver() driver.Driver { return fakeDriver{} }

func (c *cluster) Connect(context.Context) (driver.Conn, error) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	next := c.servers[0]
	if len(c.servers) > 1 {
		c.servers = c.servers[1:]
	}

	if next == nil {
		return nil, errDown
	}

	return &wire{server: next}, nil
}

// wire is a connection to a server.
type wire struct {
	server *server
	isCut  bool
}

func (w *wire) Begin() (driver.Tx, error) { return w, nil }
func (w *wire) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return w, w.server.answer("BEGIN")
}
func (w *wire) CheckNamedValue(*driver.NamedValue) error { return nil }
func (w *wire) Close() error                             { return nil }
func (w *wire) Commit() error                            { return w.server.answer("COMMIT") }
func (w *wire) IsValid() bool                            { return !w.isCut }
func (w *wire) Ping(context.Context) error               { return w.server.answer("PING") }
func (w *wire) Prepare(string) (driver.Stmt, error)      { return nil, driver.ErrSkip }
func (w *wire) ResetSession(context.Context) error       { return nil }
func (w *wire) Rollback() error                          { return w.server.answer("ROLLBACK") }

func (w *wire) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	// As the driver of MySQL, it prepares a statement that has arguments.
	if len(args) > 0 {
		return nil, driver.ErrSkip
	}

	return driver.ResultNoRows, w.server.answer(query)
}

func (w *wire) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if len(args) > 0 {
		return nil, driver.ErrSkip
	}

	switch query {
	case whereAmI:
		return w.server.place()
	case onlyReads[Postgres]:
		return &row{values: []driver.Value{w.server.readOnly}}, w.server.answer("STATE")
	default:
		return &row{values: []driver.Value{int64(1)}}, w.server.answer(query)
	}
}

func (w *wire) PrepareContext(_ context.Context, query string) (driver.Stmt, error) {
	if w.server.plain {
		return plainStatement{}, nil
	}

	return &preparedWire{wire: w, query: query}, w.server.answer("PREPARE")
}

// plainStatement is a statement without a context.
type plainStatement struct{}

func (plainStatement) Close() error                               { return nil }
func (plainStatement) NumInput() int                              { return -1 }
func (plainStatement) Exec([]driver.Value) (driver.Result, error) { return driver.ResultNoRows, nil }
func (plainStatement) Query([]driver.Value) (driver.Rows, error)  { return nil, driver.ErrSkip }

// preparedWire is a statement prepared on a connection.
type preparedWire struct {
	plainStatement
	wire  *wire
	query string
}

func (p *preparedWire) ExecContext(ctx context.Context, _ []driver.NamedValue) (driver.Result, error) {
	return p.wire.ExecContext(ctx, p.query, nil)
}

func (p *preparedWire) QueryContext(ctx context.Context, _ []driver.NamedValue) (driver.Rows, error) {
	return p.wire.QueryContext(ctx, p.query, nil)
}

// row is an answer of one row.
type row struct {
	values []driver.Value
	isRead bool
}

func (r *row) Columns() []string { return make([]string, len(r.values)) }
func (r *row) Close() error      { return nil }

func (r *row) Next(into []driver.Value) error {
	if r.isRead {
		return io.EOF
	}

	r.isRead = true
	copy(into, r.values)

	return nil
}

// stateFailure is an error of PostgreSQL, with its state.
type stateFailure struct{ state, message string }

func (e stateFailure) Error() string    { return e.message }
func (e stateFailure) SQLState() string { return e.state }

var (
	readOnlyPostgres   = stateFailure{"25006", "cannot execute INSERT in a read-only transaction"}
	errReadOnly        = errors.New("Error 1290 (HY000): The MySQL server is running with the --read-only option so it")
	errOnlySuper       = errors.New("Error 1290 (HY000): The MySQL server is running with the --super-read-only option")
	errReadOnlyMariaDB = errors.New("Error 1290 (HY000): The MariaDB server is running with the --read-only=ON option so")
	changedPlan        = stateFailure{"0A000", "cached plan must not change result type"}
)

// pooled is a pool of one connection to the servers.
func pooled(t *testing.T, opens connector, reached ...*server) *DB {
	t.Helper()

	opens.Connector = &cluster{servers: reached}
	db := sql.OpenDB(opens)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	return &DB{DB: db, Dialect: Postgres}
}

// mainServer opens the connections of DATABASE_URL.
func mainServer() connector { return connector{servers: &servers{isMain: true}} }

// ranBy are the statements that the server ran, joined.
func ranBy(s *server) string {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	return strings.Join(s.ran, " ")
}
