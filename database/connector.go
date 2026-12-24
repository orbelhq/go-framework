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
// own, which would otherwise look like the failure of a call to another service. It runs setup on each new connection,
// so that the statement timeout holds for every one the pool opens.
type connector struct {
	driver.Connector
	setup []string
}

func (c connector) Connect(ctx context.Context) (driver.Conn, error) {
	ctx, stop := context.WithTimeout(ctx, connectWait)
	defer stop()

	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, &unreachableError{err}
	}

	for _, statement := range c.setup {
		if err := setUp(ctx, conn, statement); err != nil {
			return nil, &unreachableError{errors.Join(err, conn.Close())}
		}
	}

	return conn, nil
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

// openPool is the pool of a driver, with the errors of its connections marked, each run with setup as it opens.
// SQLite, a file, has no connector, and ignores the setup.
func openPool(name, source string, setup ...string) (*sql.DB, error) {
	db, err := sql.Open(name, source)
	if err != nil {
		return nil, err
	}

	opener, hasConnector := db.Driver().(driver.DriverContext)
	if !hasConnector {
		return db, nil
	}

	connections, err := opener.OpenConnector(source)

	return sql.OpenDB(connector{Connector: connections, setup: setup}), errors.Join(err, db.Close())
}
