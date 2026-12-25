package database

import (
	"context"
	"fmt"
	"strings"
)

// aloneMark is the first line of a file that runs out of a transaction.
const aloneMark = "-- orbel:no-transaction"

// unboundPostgres removes the limits of the session: a statement such as CREATE INDEX CONCURRENTLY makes nobody wait
// while it does, and a limit would leave it half done.
const unboundPostgres = "SET lock_timeout = 0; SET statement_timeout = 0"

// runsAlone tells whether the file runs out of a transaction. The mark changes nothing on MySQL, which commits each
// CREATE, ALTER or DROP by itself, nor on SQLite, whose transaction keeps the other runs out.
func (m migrator) runsAlone(file file) bool {
	first, _, _ := strings.Cut(file.statements, "\n")

	return m.dialect == Postgres && strings.TrimSuffix(first, "\r") == aloneMark
}

// applyAlone runs the file out of a transaction, then records it. No row can keep a second run of the file out
// meanwhile: the session takes the lock of the migrations, then looks whether another run applied the file.
func (m migrator) applyAlone(ctx context.Context, file file) error {
	if err := take(ctx, m.conn, takePostgres); err != nil {
		return fmt.Errorf("%s: %w", file.name, err)
	}

	recorded, err := m.countRows(ctx, m.conn, file.name)
	if err != nil {
		return err
	}

	if recorded > 0 {
		return errAppliedByAnotherRun
	}

	return m.runAlone(ctx, file)
}

// runAlone runs the statement of the file and records it, even when the context ends in between. PostgreSQL runs
// several statements sent together in one transaction, and refuses there the ones that the mark is for: such a file
// holds one.
func (m migrator) runAlone(ctx context.Context, file file) error {
	if _, err := m.conn.ExecContext(ctx, unboundPostgres); err != nil {
		return fmt.Errorf("%s: %w", file.name, err)
	}

	if _, err := m.conn.ExecContext(ctx, file.statements); err != nil {
		return fmt.Errorf("%s: %w (it ran out of a transaction: undo what it left, such as an invalid index, "+
			"before migrating again)", file.name, err)
	}

	return m.record(context.WithoutCancel(ctx), m.conn, file.name)
}
