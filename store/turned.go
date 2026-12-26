package store

import (
	"context"
	"database/sql"
	"regexp"
	"strings"

	"github.com/orbelhq/go-framework/v2/database"
)

// turned is the connection to a SQLite database out of a transaction: each write waits for its turn first, then takes a
// connection of the pool. The writes that wait leave the connections to the reads.
type turned struct{ db *database.DB }

func (t turned) ExecContext(ctx context.Context, query string, args ...any) (done sql.Result, err error) {
	err = t.db.InTurn(ctx, func() error {
		done, err = t.db.ExecContext(ctx, query, args...)

		return err
	})

	return done, err
}

func (t turned) QueryContext(ctx context.Context, query string, args ...any) (found *sql.Rows, err error) {
	if !mayWrite(query) {
		return t.db.QueryContext(ctx, query, args...)
	}

	err = t.db.InTurn(ctx, func() error {
		found, err = t.db.QueryContext(ctx, query, args...)

		return err
	})

	return found, err
}

func (t turned) QueryRowContext(ctx context.Context, query string, args ...any) (found *sql.Row) {
	if !mayWrite(query) {
		return t.db.QueryRowContext(ctx, query, args...)
	}

	err := t.db.InTurn(ctx, func() error {
		found = t.db.QueryRowContext(ctx, query, args...)

		return nil
	})
	if err != nil {
		// Nothing makes a row of this error: the query meets the same one, the end of ctx or the lock of SQLite.
		return t.db.QueryRowContext(ctx, query, args...)
	}

	return found
}

// writing finds what changes rows in a query, such as an INSERT ... RETURNING, also behind a WITH.
var writing = regexp.MustCompile(`(?i)\b(INSERT|UPDATE|DELETE|REPLACE\s+INTO)\b`)

// mayWrite tells whether a query may change rows. A SELECT never does; a word of a text or of a name can make a WITH
// that only reads wait for its turn.
func mayWrite(query string) bool {
	const reading = "SELECT "

	isSelect := len(query) >= len(reading) && strings.EqualFold(query[:len(reading)], reading)

	return !isSelect && writing.MatchString(query)
}
