// Package data stores models in tables: a JSON file per table, enough to prototype without a database.
package data

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sync"
)

var tableName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Storage holds the tables of the API under one folder, storage/data by default (STORAGE_PATH).
type Storage struct {
	path string
	lock *sync.Mutex
}

// NewStorage returns the storage of the folder. Every table of a storage shares one lock, so concurrent requests
// never lose a write.
func NewStorage(path string) *Storage {
	return &Storage{path: path, lock: &sync.Mutex{}}
}

// Table returns the table, storage/data/users.json for "users". It panics on a name that is not snake_case.
func (s *Storage) Table(name string) Table {
	if !tableName.MatchString(name) {
		panic(fmt.Sprintf("orbel: %q is not a valid table name", name))
	}

	return Table{file: filepath.Join(s.path, name+".json"), lock: s.lock}
}

// Unique tells whether no other row than id holds the value in the column of the table: the unique rule.
func (s *Storage) Unique(table, column string, value any, id int) (bool, error) {
	rows, err := s.Table(table).Paginate(Page{Number: 1, Size: 2}, map[string]any{column: value})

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
