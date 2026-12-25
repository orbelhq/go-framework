package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"time"
)

// unreachableError is the error of a connection that could not be opened: the server is down, or has too many.
type unreachableError struct{ error }

func (e *unreachableError) Unwrap() error {
	return e.error
}

// IsBusy tells whether the database could not take a statement, which changed nothing: it is down, has too many
// connections, or gave up on a lock or a deadlock. The same statement may pass in a moment.
func (db *DB) IsBusy(err error) bool {
	_, unreachable := errors.AsType[*unreachableError](err)
	_, refused := errors.AsType[*refusedError](err)

	return unreachable || refused || db.Dialect.IsBusy(err)
}

// IsLost tells whether the connection broke before the answer: a change may be made, or not.
func (db *DB) IsLost(err error) bool {
	_, lost := errors.AsType[*lostError](err)

	return lost || errors.Is(err, driver.ErrBadConn) || db.Dialect.IsLost(err)
}

// connectWait is how long a connection may take to open: database/sql opens some of them with no request behind, whose
// deadline would end the wait for a server that is frozen.
const connectWait = 10 * time.Second

// connector opens the connections of a driver, and marks the error of one that could not be opened: each driver has its
// own, which would otherwise look like the failure of a call to another service. It runs setup on each new connection,
// so that the statement timeout holds for every one the pool opens.
type connector struct {
	driver.Connector
	setup   []string
	servers *servers
	isMySQL bool
}

func (c connector) Connect(ctx context.Context) (driver.Conn, error) {
	ctx, stop := context.WithTimeout(ctx, connectWait)
	defer stop()

	// Read first: a connection that opens while the pool leaves its server is not used again.
	generation := c.servers.current()

	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, c.unreachable(err)
	}

	for _, statement := range c.setup {
		if err := setUp(ctx, conn, statement); err != nil {
			return nil, c.unreachable(errors.Join(err, conn.Close()))
		}
	}

	return c.marked(ctx, conn, generation)
}

// unreachable is the error of a connection that could not be opened.
func (c connector) unreachable(err error) error {
	return &unreachableError{c.servers.named(err)}
}

// marked is the connection to a server with its errors marked. One of another driver stays as it is.
func (c connector) marked(ctx context.Context, conn driver.Conn, generation int64) (driver.Conn, error) {
	server, ok := conn.(serverConnection)
	if !ok {
		return conn, nil
	}

	marked := &connection{serverConnection: server, servers: c.servers, generation: generation}
	if !c.isMySQL {
		return marked, nil
	}

	at, err := placeOf(ctx, server)
	if err != nil {
		return nil, c.unreachable(errors.Join(err, conn.Close()))
	}

	at.connector = c.Connector
	marked.place = at

	return marked, nil
}

// setUp runs a statement of the setup on a new connection. A connection that cannot run it is closed rather than handed
// to a request without its statement timeout. An empty statement, and a driver that cannot run a statement on its raw
// connection, leave the connection as it is.
func setUp(ctx context.Context, conn driver.Conn, statement string) error {
	execer, ok := conn.(driver.ExecerContext)
	if statement == "" || !ok {
		return nil
	}

	_, err := execer.ExecContext(ctx, statement, nil)

	return err
}

// openPool is the pool of a driver, whose connections open as the connector says. SQLite, a file, has none, and ignores
// it.
func openPool(name, source string, opens connector) (*sql.DB, error) {
	db, err := sql.Open(name, source)
	if err != nil {
		return nil, err
	}

	opener, hasConnector := db.Driver().(driver.DriverContext)
	if !hasConnector {
		return db, nil
	}

	opens.Connector, err = opener.OpenConnector(source)
	opens.isMySQL = name == MySQL.driver()

	return sql.OpenDB(opens), errors.Join(err, db.Close())
}
