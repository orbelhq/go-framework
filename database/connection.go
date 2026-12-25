package database

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"strings"
)

// lostError is the error of a connection that broke before the answer: the statement ran, or not.
type lostError struct{ error }

func (e *lostError) Unwrap() error { return e.error }

// refusedError is the error of a statement that changed nothing and that another connection may take.
type refusedError struct{ error }

func (e *refusedError) Unwrap() error { return e.error }

// serverConnection is what the drivers of PostgreSQL and MySQL give.
type serverConnection interface {
	driver.Conn
	driver.ConnBeginTx
	driver.ConnPrepareContext
	driver.ExecerContext
	driver.NamedValueChecker
	driver.Pinger
	driver.QueryerContext
	driver.SessionResetter
}

// connection is a connection to a server, whose errors are marked for IsBusy and IsLost.
type connection struct {
	serverConnection
	servers *servers
	// generation is the one of the servers when the connection opened.
	generation int64
	// transaction is the one that runs, nil out of any.
	transaction *driver.TxOptions
	// ended is the error of the context of the last statement, once it is over; nil before any.
	ended func() error
	// place is where the statements of the connection run, on MySQL.
	place place
}

// DriverConn is the connection of the driver behind the one that the Raw method of sql.Conn gives, for what only the
// driver does, such as the COPY of PostgreSQL.
func DriverConn(conn any) any {
	if c, ok := conn.(*connection); ok {
		return c.serverConnection
	}

	return conn
}

// mark tells what an error of the driver means, and whether it is of a replica. The end of the context is the choice of
// the caller: it means nothing more.
func (c *connection) mark(ctx context.Context, err error) error {
	c.ended = ctx.Err
	err = c.servers.named(err)

	if err == nil || ctx.Err() != nil {
		return err
	}

	if c.isRefusedWrite(err) {
		c.leave()

		return &refusedError{err}
	}

	return outageOf(err)
}

// outageOf marks the error of a statement that the server did not run, or whose answer is lost.
func outageOf(err error) error {
	switch {
	case isStalePlan(err):
		return &refusedError{err}
	case isBroken(err):
		return &lostError{err}
	default:
		return err
	}
}

// isStalePlan tells whether PostgreSQL refused the plan of a prepared statement, older than a change of its table. The
// driver forgets it: the statement passes the next time.
func isStalePlan(err error) bool {
	return hasState(err, []string{"0A000"}) && strings.Contains(err.Error(), "cached plan")
}

// isBroken tells whether the connection ended before the answer.
func isBroken(err error) bool {
	_, isNet := errors.AsType[*net.OpError](err)

	return isNet || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

// ask runs a statement, and once more when only its plan was refused: it changed nothing. In a transaction, which the
// refusal ends, the caller starts again.
func ask[T any](ctx context.Context, c *connection, run func() (T, error)) (T, error) {
	answer, err := run()
	if err != nil && c.transaction == nil && isStalePlan(err) {
		answer, err = run()
	}

	return answer, c.mark(ctx, err)
}

func (c *connection) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	return ask(ctx, c, func() (driver.Result, error) { return c.serverConnection.ExecContext(ctx, query, args) })
}

func (c *connection) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	return ask(ctx, c, func() (driver.Rows, error) { return c.serverConnection.QueryContext(ctx, query, args) })
}

func (c *connection) Ping(ctx context.Context) error {
	return c.mark(ctx, c.serverConnection.Ping(ctx))
}

// ResetSession is called before each use of the connection but the first: one to a server that was left is not used.
func (c *connection) ResetSession(ctx context.Context) error {
	c.ended = nil

	if !c.IsValid() {
		return driver.ErrBadConn
	}

	return c.serverConnection.ResetSession(ctx)
}

// IsValid tells whether the pool may keep the connection.
func (c *connection) IsValid() bool {
	return c.generation == c.servers.current() && c.isOpen()
}

// isOpen tells whether the driver can still use the connection.
func (c *connection) isOpen() bool {
	validator, ok := c.serverConnection.(driver.Validator)

	return !ok || validator.IsValid()
}

func (c *connection) BeginTx(ctx context.Context, options driver.TxOptions) (driver.Tx, error) {
	tx, err := c.serverConnection.BeginTx(ctx, options)
	if err != nil {
		return nil, c.mark(ctx, err)
	}

	c.transaction = &options

	return &transaction{Tx: tx, on: c}, nil
}

// transaction is a transaction of a connection, whose errors are marked.
type transaction struct {
	driver.Tx
	on *connection
}

func (t *transaction) Commit() error {
	err := t.on.mark(context.Background(), t.Tx.Commit())
	t.on.transaction = nil

	return err
}

func (t *transaction) Rollback() error {
	t.on.transaction = nil

	return t.Tx.Rollback()
}

func (c *connection) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	stmt, err := c.serverConnection.PrepareContext(ctx, query)
	if err != nil {
		return nil, c.mark(ctx, err)
	}

	prepared, ok := stmt.(serverStatement)
	if !ok {
		return stmt, nil
	}

	return &statement{serverStatement: prepared, on: c}, nil
}

// serverStatement is a prepared statement of the drivers of PostgreSQL and MySQL.
type serverStatement interface {
	driver.Stmt
	driver.StmtExecContext
	driver.StmtQueryContext
}

// statement is a prepared statement of a connection, whose errors are marked.
type statement struct {
	serverStatement
	on *connection
}

func (s *statement) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	result, err := s.serverStatement.ExecContext(ctx, args)

	return result, s.mark(ctx, err)
}

func (s *statement) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	rows, err := s.serverStatement.QueryContext(ctx, args)

	return rows, s.mark(ctx, err)
}

// mark is the one of the connection. The driver keeps a refused plan as long as its statement: out of a transaction,
// ErrBadConn makes database/sql prepare it again on another connection.
func (s *statement) mark(ctx context.Context, err error) error {
	if err != nil && s.on.transaction == nil && isStalePlan(err) {
		return driver.ErrBadConn
	}

	return s.on.mark(ctx, err)
}
