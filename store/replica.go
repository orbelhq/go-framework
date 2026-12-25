package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/orbelhq/go-framework/v3/database"
)

// errReplica is the refusal of a write by a replica, which is a mistake of the code.
var errReplica = errors.New("store: a replica only reads: write with the storage that it comes from")

// NewWithReplica returns the storage of a database whose Replica reads another one, as database.OpenReplica gives it.
func NewWithReplica(db, replica *database.DB) *Storage {
	storage := &Storage{db: db}
	storage.replica = &Storage{db: replica, main: storage}
	storage.replica.replica = storage.replica

	return storage
}

// Replica is the same storage, read in the replica of DATABASE_READ_URL, or in the same database without that setting.
// It is for the reads that may miss the last changes, such as a list or a report:
//
//	reports := store.NewTable[Report](app.Storage().Replica())
//
// In a transaction of the main database it reads in that transaction. It refuses every write, but for one that a query
// hides from it, such as an INSERT ... RETURNING given to QueryContext: only the server of a real replica refuses that
// one, out of a transaction.
func (s *Storage) Replica() *Storage {
	return s.replica
}

// writable refuses the writes of a replica.
func (s *Storage) writable() error {
	if s.main != nil {
		return errReplica
	}

	return nil
}

// readOnly is a connection that refuses to run a statement.
type readOnly struct{ Connection }

func (readOnly) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, errReplica
}
