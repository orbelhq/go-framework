package database

import (
	"context"
	"database/sql"
	"errors"
	"slices"
)

// pendingFiles are the names of the files of dir not applied yet, in name order.
func pendingFiles(ctx context.Context, db session, dir string) ([]string, error) {
	migrations, err := status(ctx, db, dir)

	return pendingNames(migrations), err
}

// pendingNames are the names of the migrations not applied yet, in name order.
func pendingNames(status []Migration) []string {
	pending := slices.DeleteFunc(slices.Clone(status), func(migration Migration) bool {
		return migration.AppliedAt != nil
	})
	names := make([]string, len(pending))

	for i, migration := range pending {
		names[i] = migration.Name
	}

	return names
}

// Status lists the files of dir in name order, with when each was applied.
func Status(ctx context.Context, db *DB, dir string) ([]Migration, error) {
	return status(ctx, db, dir)
}

// status lists the files of dir with when each was applied, read through the session.
func status(ctx context.Context, db session, dir string) ([]Migration, error) {
	names, err := migrationFiles(dir)
	if err != nil {
		return nil, err
	}

	done, err := appliedAt(ctx, db)
	if err != nil {
		return nil, err
	}

	return withDates(names, done), nil
}

// withDates are the migrations of the names, with when each was applied.
func withDates(names []string, done map[string]string) []Migration {
	migrations := make([]Migration, len(names))

	for i, name := range names {
		migrations[i].Name = name

		if at, isApplied := done[name]; isApplied {
			migrations[i].AppliedAt = &at
		}
	}

	return migrations
}

// appliedAt reads when each migration was applied, from the migrations table, which it creates if needed. Two runs
// at once may both create it: on PostgreSQL, the CREATE of one fails on a catalog of the server once the other
// commits. A table that reads is there, whichever run created it, so the error of its CREATE counts only when the
// table cannot be read.
func appliedAt(ctx context.Context, db session) (map[string]string, error) {
	_, createErr := db.ExecContext(ctx, createMigrations)

	rows, err := db.QueryContext(ctx, "SELECT name, applied_at FROM migrations")
	if err != nil {
		return nil, errors.Join(createErr, err)
	}

	defer func() { _ = rows.Close() }()

	return scanApplied(rows)
}

// scanApplied reads the rows of the migrations table, until one fails.
func scanApplied(rows *sql.Rows) (map[string]string, error) {
	done := map[string]string{}

	var err error

	for err == nil && rows.Next() {
		err = scanMigration(rows, done)
	}

	return done, errors.Join(err, rows.Err())
}

// scanMigration reads one row of the migrations table into done.
func scanMigration(rows *sql.Rows, done map[string]string) error {
	var name, at string

	err := rows.Scan(&name, &at)
	done[name] = at

	return err
}
