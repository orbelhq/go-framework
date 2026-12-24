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

	return unreachable || db.Dialect.IsBusy(err)
}

// connectWait is how long a connection may take to open: database/sql opens some of them with no request behind, whose
// deadline would end the wait for a server that is frozen.
const connectWait = 10 * time.Second

// connector opens the connections of a driver, and marks the error of one that could not be opened: each driver has its
// own, which would otherwise look like the failure of a call to another service. It runs limit on each new connection,
// so that the statement timeout holds for every one the pool opens.
type connector struct {
	driver.Connector
	limit string
}

func (c connector) Connect(ctx context.Context) (driver.Conn, error) {
	ctx, stop := context.WithTimeout(ctx, connectWait)
	defer stop()

	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, &unreachableError{err}
	}

	if err := limitConn(ctx, conn, c.limit); err != nil {
		return nil, &unreachableError{errors.Join(err, conn.Close())}
	}

	return conn, nil
}

// limitConn runs the limit statement on a new connection. A connection that cannot run it is closed rather than handed
// to a request without its statement timeout. An empty limit, and a driver that cannot run a statement on its raw
// connection, leave the connection as it is.
func limitConn(ctx context.Context, conn driver.Conn, limit string) error {
	execer, ok := conn.(driver.ExecerContext)
	if limit == "" || !ok {
		return nil
	}

	_, err := execer.ExecContext(ctx, limit, nil)

	return err
}

// openPool is the pool of a driver, with the errors of its connections marked, each run with limit as it opens.
// SQLite, a file, has no connector, and ignores the limit.
func openPool(name, source, limit string) (*sql.DB, error) {
	db, err := sql.Open(name, source)
	if err != nil {
		return nil, err
	}

	opener, hasConnector := db.Driver().(driver.DriverContext)
	if !hasConnector {
		return db, nil
	}

	connections, err := opener.OpenConnector(source)

	return sql.OpenDB(connector{Connector: connections, limit: limit}), errors.Join(err, db.Close())
}
