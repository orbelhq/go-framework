package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"sync"
)

// ErrNoTransaction is the error of Lock outside a Transaction of its storage.
var ErrNoTransaction = errors.New("a lock needs a transaction: call Lock in the work of Storage.Transaction")

// Transaction runs work in one transaction of the storage. Every call of a Table, of Exists and of Unique made with
// the ctx that work receives is part of it, from the goroutines of work too. It commits when work returns nil, and
// rolls back when work returns an error or panics, the panic going on. After a call that failed, return its error:
// PostgreSQL refuses every later statement of the transaction, and its commit rolls back.
//
// A Transaction called with a ctx already in one of the same storage runs work in it: the outer one commits or rolls
// back. Once a transaction ended, a call with its ctx is sql.ErrTxDone. Lock the rows in a fixed order, such as by id:
// a database ends one of two transactions that wait for each other.
//
// Inside work, use its ctx only: a call with another ctx waits for the end of the transaction, which waits for work,
// so on JSON storage it never returns, and on SQLite a write fails after the busy timeout. On JSON storage, the
// transaction holds the lock of every table until it ends, so keep work short; it writes each changed file at the
// commit, in name order, all of them or none when one would pass 8 MiB (ErrFull), and a crash between two files keeps
// the first.
func (s *Storage) Transaction(ctx context.Context, work func(ctx context.Context) error) error {
	return s.tables.transaction(ctx, work)
}

// SQLTx is the transaction of the ctx that Transaction gave, for raw SQL in the same transaction: false on JSON
// storage and outside a transaction. Transaction commits or rolls it back: do not call its Commit or Rollback, nor use
// it while other goroutines of work call the store.
func (s *Storage) SQLTx(ctx context.Context) (*sql.Tx, bool) {
	return s.tables.sqlTx(ctx)
}

// Lock returns the model and keeps it for the transaction of ctx: until it ends, no other transaction locks it nor
// changes it. It is ErrNoTransaction outside a Transaction of the storage, and a *NotFoundError when the model does
// not exist. SQLite has no lock of a row: a database that database.Open opened begins each transaction with the
// write lock of the whole database (_txlock=immediate), and Lock reads the row. Lock reads FOR UPDATE with a dialect
// that has the method LockClause, as database.Postgres and database.MySQL: a dialect of the project that wraps one
// keeps it only by giving that method too.
func (s *Table[T]) Lock(ctx context.Context, id int) (T, error) {
	row, err := s.table.Lock(ctx, id)
	if err != nil {
		return *new(T), err
	}

	return s.found(id, row)
}

// sqlTxKey finds in a context the transaction of a database.
type sqlTxKey struct{ db *sql.DB }

// sqlTx is a transaction of a database, shared by the goroutines of its work: one connection, which runs one
// statement at a time.
type sqlTx struct {
	ending
	tx *sql.Tx
}

// ending is the state of a transaction that the goroutines of its work share: its lock, and whether it ended.
type ending struct {
	lock  sync.Mutex
	ended bool
}

// join runs work in the transaction, unless it ended.
func (e *ending) join(ctx context.Context, work func(ctx context.Context) error) error {
	e.lock.Lock()
	ended := e.ended
	e.lock.Unlock()

	if ended {
		return sql.ErrTxDone
	}

	return work(ctx)
}

// end ends the transaction.
func (e *ending) end() {
	e.lock.Lock()
	defer e.lock.Unlock()

	e.ended = true
}

// executor runs the statements of a table: the database, or the transaction of the context.
type executor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// transactionOf is the transaction of the database that ctx is in.
func transactionOf(ctx context.Context, db *sql.DB) (*sqlTx, bool) {
	tx, ok := ctx.Value(sqlTxKey{db: db}).(*sqlTx)

	return tx, ok
}

func (s sqlStorage) sqlTx(ctx context.Context) (*sql.Tx, bool) {
	if tx, ok := transactionOf(ctx, s.db); ok {
		return tx.tx, true
	}

	return nil, false
}

func (s sqlStorage) transaction(ctx context.Context, work func(ctx context.Context) error) error {
	if tx, ok := transactionOf(ctx, s.db); ok {
		return tx.join(ctx, work)
	}

	return s.newTransaction(ctx, work)
}

// newTransaction begins a transaction, runs work with it in its context, and commits when work returns nil.
func (s sqlStorage) newTransaction(ctx context.Context, work func(ctx context.Context) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	// Once committed, the rollback does nothing; after an error or a panic of work, it ends the transaction.
	defer func() { _ = tx.Rollback() }()

	return s.run(ctx, &sqlTx{tx: tx}, work)
}

// run runs work with the transaction in its context, and commits it when work returns nil and ctx has not ended. The
// transaction ends then, or when work fails or panics.
func (s sqlStorage) run(ctx context.Context, tx *sqlTx, work func(ctx context.Context) error) error {
	defer tx.end()

	if err := within(ctx, sqlTxKey{db: s.db}, tx, work); err != nil {
		return err
	}

	return tx.tx.Commit()
}

// within runs work with the transaction in its context, under its key, and is its error, or that of ctx once it
// ended: a transaction does not commit then.
func within(ctx context.Context, key, tx any, work func(ctx context.Context) error) error {
	return cmp.Or(work(context.WithValue(ctx, key, tx)), ctx.Err())
}

// on is the executor of a statement of the table, and its release once the statement and its rows are read: the
// transaction of ctx on its database, held for that statement, or the database.
func (t sqlTable) on(ctx context.Context) (executor, func()) {
	tx, ok := transactionOf(ctx, t.db)
	if !ok {
		return t.db, func() {}
	}

	tx.lock.Lock()

	return tx.tx, tx.lock.Unlock
}

// locker is a dialect that locks the rows it reads: database.Postgres and database.MySQL, whose LockClause is
// " FOR UPDATE". SQLite has no such clause, and Dialect does not change.
type locker interface {
	LockClause() string
}

// Lock reads the row in the transaction of ctx, locked until the transaction ends, or nil when it does not exist.
func (t sqlTable) Lock(ctx context.Context, id int) (record, error) {
	if _, ok := transactionOf(ctx, t.db); !ok {
		return nil, ErrNoTransaction
	}

	clause := ""
	if dialect, ok := t.dialect.(locker); ok {
		clause = dialect.LockClause()
	}

	return t.first(ctx, "SELECT * FROM "+t.table()+" WHERE "+t.idIs()+clause, id)
}
