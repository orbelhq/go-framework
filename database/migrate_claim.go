package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// claimThenRun records the file, runs it, then makes sure that its row is still there.
func (m migrator) claimThenRun(ctx context.Context, tx *sql.Tx, file file) error {
	if err := m.onPostgres(ctx, tx, waitForRun); err != nil {
		return err
	}

	if err := m.claim(ctx, tx, file.name); err != nil {
		return err
	}

	if err := m.onPostgres(ctx, tx, boundPostgres); err != nil {
		return err
	}

	if err := m.runFile(ctx, tx, file); err != nil {
		return err
	}

	return m.kept(ctx, tx, file.name)
}

// onPostgres runs a statement on PostgreSQL alone.
func (m migrator) onPostgres(ctx context.Context, tx *sql.Tx, statement string) error {
	if m.dialect != Postgres {
		return nil
	}

	_, err := tx.ExecContext(ctx, statement)

	return err
}

// errAppliedByAnotherRun tells that another run applied the file since this one read which files were pending.
var errAppliedByAnotherRun = errors.New("applied by another run")

// claim records the file before it runs; a row that a constraint refuses is that of another run, which applied it.
func (m migrator) claim(ctx context.Context, tx *sql.Tx, name string) error {
	err := m.record(ctx, tx, name)
	if err != nil && m.dialect.IsConflict(err) {
		return errAppliedByAnotherRun
	}

	return err
}

// errRowRemoved tells that a file removed its own row from the migrations table, or the table.
var errRowRemoved = errors.New("the file removed its row from the migrations table")

// kept makes sure that the row that claim wrote is still there once the file ran: a file that drops the migrations
// table, or deletes its row, is rolled back rather than applied again by the next run.
func (m migrator) kept(ctx context.Context, tx *sql.Tx, name string) error {
	rows, err := m.countRows(ctx, tx, name)
	if err != nil {
		return err
	}

	if rows != 1 {
		return fmt.Errorf("%s: %w", name, errRowRemoved)
	}

	return nil
}

// countRows is how many rows the migrations table has for the file: 1 once it is applied.
func (m migrator) countRows(ctx context.Context, on session, name string) (int, error) {
	var rows int
	if err := on.QueryRowContext(ctx, countMigration(m.dialect), name).Scan(&rows); err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}

	return rows, nil
}

// countMigration counts the rows of a migration, with the placeholder of the dialect.
func countMigration(dialect Dialect) string {
	return "SELECT count(*) FROM migrations WHERE name = " + dialect.Placeholder(1)
}
