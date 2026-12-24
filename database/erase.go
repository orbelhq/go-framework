package database

import "context"

// erasers write, for each database, the script that erases what the connection has open. On SQLite, the views go first,
// then the virtual tables, which take their own tables with them; the script is one transaction, so that an API that
// runs meanwhile sees the tables before it or none.
var erasers = map[Dialect]string{
	SQLite: `SELECT 'PRAGMA foreign_keys = OFF; BEGIN IMMEDIATE; ' || coalesce(group_concat(statement, ' '), '') || ` +
		`' COMMIT; PRAGMA foreign_keys = ON;' FROM (` +
		`SELECT 'DROP ' || type || ' IF EXISTS "' || replace(name, '"', '""') || '";' AS statement FROM sqlite_master ` +
		`WHERE type IN ('table', 'view') AND substr(name, 1, 7) <> 'sqlite_' ` +
		`ORDER BY type = 'table', sql NOT LIKE 'CREATE VIRTUAL%')`,
	Postgres: "SELECT format('DROP SCHEMA %1$I CASCADE; CREATE SCHEMA %1$I', current_schema())",
	MySQL:    "SELECT REPLACE('DROP DATABASE `?`; CREATE DATABASE `?`; USE `?`', '?', REPLACE(DATABASE(), '`', '``'))",
}

// Erase drops every table of the database with its rows, that of the migrations included, for Migrate to write them
// again: the whole file with SQLite, the schema that is open with PostgreSQL, and the whole database with MySQL, whose
// user needs the right to create it again. What else they hold goes too, whoever made it. It takes a database of
// OpenForMigrations.
func Erase(ctx context.Context, db *DB) error {
	var script string
	if err := db.QueryRowContext(ctx, erasers[db.Dialect]).Scan(&script); err != nil {
		return err
	}

	_, err := db.ExecContext(ctx, script)

	return err
}
