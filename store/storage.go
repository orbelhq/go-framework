// Package store stores the models of the API in the tables of its database, that the migrations created.
package store

import (
	"context"
	"database/sql"

	"github.com/orbelhq/go-framework/v2/database"
)

// Storage holds the tables of the API: app.Storage().
type Storage struct {
	db *database.DB
	// replica reads the copy of the database; main is the storage that a replica comes from, nil for the main one.
	replica *Storage
	main    *Storage
}

// New returns the storage of a database, as database.Open gives it, which is its own replica.
func New(db *database.DB) *Storage {
	return NewWithReplica(db, db)
}

// Connection runs SQL: the database, or a transaction of it.
type Connection interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Connection is where a query of the project runs: the transaction that the context carries, or the database. Give the
// values as arguments, never in the text of the query.
func (s *Storage) Connection(ctx context.Context) Connection {
	connection := s.connection(ctx)
	if s.main != nil {
		return readOnly{connection}
	}

	return connection
}

// connection is the transaction that the context carries, or the database, where the writes of SQLite take turns.
func (s *Storage) connection(ctx context.Context) Connection {
	if tx := s.transactionOf(ctx); tx != nil {
		return tx
	}

	if s.db.Dialect == database.SQLite {
		return turned{s.db}
	}

	return s.db.DB
}

// write runs a write that ends after its query, such as one whose row is still to read, all of it in its turn.
func (s *Storage) write(ctx context.Context, work func(on Connection) error) error {
	if tx := s.transactionOf(ctx); tx != nil {
		return work(tx)
	}

	return s.db.InTurn(ctx, func() error { return work(s.db.DB) })
}

// transactionKey is the key of the transaction of a storage in a context.
type transactionKey struct{ storage *Storage }

// transactionOf is the transaction that the context carries, nil without one. A replica joins that of the main
// database, whose changes it would miss.
func (s *Storage) transactionOf(ctx context.Context) *sql.Tx {
	if s.main != nil {
		return s.main.transactionOf(ctx)
	}

	tx, _ := ctx.Value(transactionKey{s}).(*sql.Tx)

	return tx
}

// Transaction runs the work whole or not at all: what it writes through the context that it gets is kept when it
// returns nil, and undone when it returns an error or panics. A transaction inside another one joins it.
//
//	err := storage.Transaction(ctx, func(ctx context.Context) error {
//		if _, err := orders.Create(ctx, order); err != nil {
//			return err
//		}
//
//		_, err := products.Change(ctx, order.ProductID, (*Product).TakeOne)
//
//		return err
//	})
func (s *Storage) Transaction(ctx context.Context, work func(ctx context.Context) error) error {
	if err := s.writable(); err != nil {
		return err
	}

	if s.transactionOf(ctx) != nil {
		return work(ctx)
	}

	return s.db.InTurn(ctx, func() error { return s.begin(ctx, work) })
}

// begin runs the work in a new transaction.
func (s *Storage) begin(ctx context.Context, work func(ctx context.Context) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	// Once committed, the rollback does nothing.
	defer func() { _ = ended(ctx, tx.Rollback) }()

	if err := work(context.WithValue(ctx, transactionKey{s}, tx)); err != nil {
		return err
	}

	return ended(ctx, tx.Commit)
}

// ended runs the end of a transaction, its commit or its rollback, and waits for it until ctx ends: the driver of MySQL
// ignores the context there, and a frozen server would hold the request. The end goes on alone: the change may be made.
func ended(ctx context.Context, end func() error) error {
	done := make(chan error, 1)
	go func() { done <- end() }()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
