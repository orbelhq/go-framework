package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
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

// connector opens the connections of a driver, and marks the error of one that could not be opened: each driver has its
// own, which would otherwise look like the failure of a call to another service.
type connector struct{ driver.Connector }

func (c connector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, &unreachableError{err}
	}

	return conn, nil
}

// openPool is the pool of a driver, with the errors of its connections marked. SQLite, a file, has no connector.
func openPool(name, source string) (*sql.DB, error) {
	db, err := sql.Open(name, source)
	if err != nil {
		return nil, err
	}

	opener, hasConnector := db.Driver().(driver.DriverContext)
	if !hasConnector {
		return db, nil
	}

	connections, err := opener.OpenConnector(source)

	return sql.OpenDB(connector{connections}), errors.Join(err, db.Close())
}
