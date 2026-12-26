package database

import (
	"context"
	"errors"
	"time"
)

// errHeld is the refusal of a write that waited too long for those before it.
var errHeld = errors.New("database: another write holds the database for too long")

// turns holds the right to write in a database that takes one write at a time. A channel gives it to the goroutines in
// the order in which they asked.
type turns chan struct{}

// turnsOf are the turns of a dialect, nil for a server, which locks rows.
func turnsOf(dialect Dialect) turns {
	if dialect != SQLite {
		return nil
	}

	first := make(turns, 1)
	first <- struct{}{}

	return first
}

// next waits for the writes that came before, as long as SQLite then waits for those of another process.
func (t turns) next(ctx context.Context) error {
	select {
	case <-t:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(lockWait):
		return &refusedError{errHeld}
	}
}

// InTurn runs a write of SQLite once those that came before it have ended, and at once on a server. The lock of SQLite
// keeps no order: a write that waits for it asks again now and then, and those that come later can go before it for
// seconds. The writes of a store.Storage are already in their turn; give it those that the project makes on DB itself,
// whole, up to the commit. A write inside another one would wait for its end: IsBusy tells its error after 5 seconds.
func (db *DB) InTurn(ctx context.Context, write func() error) error {
	if db.turns == nil {
		return write()
	}

	if err := db.turns.next(ctx); err != nil {
		return err
	}

	defer func() { db.turns <- struct{}{} }()

	return write()
}
