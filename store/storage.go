// Package store stores models in tables: a JSON file per table, enough to prototype without a database, or the
// tables of a SQL database.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"sync"

	"github.com/orbelhq/go-framework/internal/noun"
)

// Storage holds the tables of the API: JSON files under one folder, storage/data by default (STORAGE_PATH), or the
// tables of a database.
type Storage struct {
	tables tables
}

// tables opens the tables of a storage.
type tables interface {
	table(name string) rowTable
}

// jsonStorage holds a JSON file per table under one folder.
type jsonStorage struct {
	path string
	lock *sync.Mutex
}

func (s jsonStorage) table(name string) rowTable {
	return jsonTable{dir: s.path, name: name + ".json", lock: s.lock}
}

// sqlStorage holds the tables of a database.
type sqlStorage struct {
	db      *sql.DB
	dialect Dialect
}

func (s sqlStorage) table(name string) rowTable {
	return sqlTable{db: s.db, dialect: s.dialect, name: name}
}

// NewStorage returns the storage of the folder. Every table of a storage shares one lock, so concurrent requests
// never lose a write. The lock is the one of a process: run a single process on JSON tables, and use the database
// storage for several.
func NewStorage(path string) *Storage {
	return &Storage{tables: jsonStorage{path: path, lock: &sync.Mutex{}}}
}

// NewSQLStorage returns the storage of a database: each table is the table of the same name, created by a
// migration. The dialect is the one database.Open gives.
func NewSQLStorage(db *sql.DB, dialect Dialect) *Storage {
	return &Storage{tables: sqlStorage{db: db, dialect: dialect}}
}

// open returns the table, storage/data/users.json or the database table users for "users". It panics on a name
// that is not snake_case.
func (s *Storage) open(name string) rowTable {
	if !noun.IsSnake(name) {
		panic(fmt.Sprintf("orbel: %q is not a valid table name", name))
	}

	return s.tables.table(name)
}

// Exists tells whether the table holds a row of that id, for the rule exists=venues.
func (s *Storage) Exists(ctx context.Context, table string, id int) (bool, error) {
	row, err := s.open(table).Find(ctx, id)

	return row != nil, err
}

// Unique tells whether no other row than id holds the value in the column of the table: the unique rule.
func (s *Storage) Unique(ctx context.Context, table, column string, value any, id int) (bool, error) {
	rows, err := s.open(table).Paginate(ctx, PageRequest{Number: 1, Size: 2}, query{where: record{column: value}})
	if err != nil {
		return false, err
	}

	for _, row := range rows.Entries {
		if row["id"] != id {
			return false, nil
		}
	}

	return true, nil
}
