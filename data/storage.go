// Package data stores models in tables: a JSON file per table, enough to prototype without a database, or the
// tables of a SQL database.
package data

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"regexp"
	"sync"
)

var tableName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Storage holds the tables of the API: JSON files under one folder, storage/data by default (STORAGE_PATH), or the
// tables of a database.
type Storage struct {
	path    string
	lock    *sync.Mutex
	db      *sql.DB
	dialect string
}

// NewStorage returns the storage of the folder. Every table of a storage shares one lock, so concurrent requests
// never lose a write. The lock is the one of a process: run a single process on JSON tables, and use the database
// storage for several.
func NewStorage(path string) *Storage {
	return &Storage{path: path, lock: &sync.Mutex{}}
}

// NewSQLStorage returns the storage of a database: each table is the table of the same name, created by a
// migration. The dialect is "sqlite", "postgres" or "mysql".
func NewSQLStorage(db *sql.DB, dialect string) *Storage {
	return &Storage{db: db, dialect: dialect}
}

// Table returns the table, storage/data/users.json or the database table users for "users". It panics on a name
// that is not snake_case.
func (s *Storage) Table(name string) Table {
	if !tableName.MatchString(name) {
		panic(fmt.Sprintf("orbel: %q is not a valid table name", name))
	}

	if s.db != nil {
		return sqlTable{db: s.db, dialect: s.dialect, name: name}
	}

	return jsonTable{file: filepath.Join(s.path, name+".json"), lock: s.lock}
}

// Exists tells whether the table holds a row of that id, for the rule exists:venues.
func (s *Storage) Exists(ctx context.Context, table string, id int) (bool, error) {
	row, err := s.Table(table).Find(ctx, id)

	return row != nil, err
}

// Unique tells whether no other row than id holds the value in the column of the table: the unique rule.
func (s *Storage) Unique(ctx context.Context, table, column string, value any, id int) (bool, error) {
	rows, err := s.Table(table).Paginate(ctx, Page{Number: 1, Size: 2}, map[string]any{column: value})

	if err != nil {
		return false, err
	}

	for _, row := range rows.Items {
		if row["id"] != id {
			return false, nil
		}
	}

	return true, nil
}
