package store_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/v2/database"
	"github.com/orbelhq/go-framework/v2/store"
	_ "modernc.org/sqlite"
)

// User is the model of most tests.
type User struct {
	ID     int        `json:"id"`
	Name   string     `json:"name"`
	Email  string     `json:"email"      store:"unique"`
	Active bool       `json:"active"`
	Tags   []string   `json:"tags"`
	SeenAt *time.Time `json:"seen_at"`
	Note   string     `json:"-"`
}

// errInactive is the refusal of the rule of a user.
var errInactive = errors.New("the user is already inactive")

// Deactivate is a rule of the model.
func (u *User) Deactivate() error {
	if !u.Active {
		return errInactive
	}

	u.Active = false

	return nil
}

type createParams struct {
	Name   string   `json:"name"`
	Email  string   `json:"email"`
	Active bool     `json:"active"`
	Tags   []string `json:"tags,omitempty"`
}

type updateParams struct {
	ID    int      `path:"id"`
	Name  *string  `json:"name,omitempty"`
	Email *string  `json:"email,omitempty"`
	Tags  []string `json:"tags,omitempty"`
}

const createUsers = `CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL,
	email TEXT NOT NULL UNIQUE, active BOOLEAN NOT NULL DEFAULT 0, tags TEXT, seen_at DATETIME);
	CREATE TABLE orders (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER REFERENCES users (id));`

// migrated is a storage on a new database, whose tables the SQL creates.
func migrated(t *testing.T, tables string) *store.Storage {
	t.Helper()

	return opened(t, migratedURL(t, tables))
}

// migratedURL is the address of a new database, whose tables the SQL creates.
func migratedURL(t *testing.T, tables string) string {
	t.Helper()

	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "0001_tables.sql"), []byte(tables), 0o600); err != nil {
		t.Fatal(err)
	}

	url := "sqlite:" + filepath.Join(folder, "database.sqlite")
	if _, err := database.MigrateURL(t.Context(), url, folder); err != nil {
		t.Fatal(err)
	}

	return url
}

func opened(t *testing.T, url string) *store.Storage {
	t.Helper()

	return store.New(openedDB(t, url))
}

// openedDB is the database of the address, until the end of the test.
func openedDB(t *testing.T, url string) *database.DB {
	t.Helper()

	db, err := database.Open(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	return db
}

// users is a table of the users of these names, all active, each of the email name@example.com.
func users(t *testing.T, names ...string) (*store.Table[User], *store.Storage) {
	t.Helper()

	storage := migrated(t, createUsers)
	table := store.NewTable[User](storage)

	for _, name := range names {
		if _, err := table.Create(t.Context(), named(name)); err != nil {
			t.Fatal(err)
		}
	}

	return table, storage
}

func named(name string) createParams {
	return createParams{Name: name, Email: name + "@example.com", Active: true}
}

// page is the page of all the rows.
var page = store.PageRequest{Number: 1, Size: 100}

// namesOf are the names that the page holds, and the error.
func namesOf(found store.Page[User], err error) string {
	names := []string{}
	for _, user := range found.Entries {
		names = append(names, user.Name)
	}

	return fmt.Sprint(names, " ", found.Total, " ", err)
}

// expect fails the test unless the printed form of a result is the one wanted.
func expect(t *testing.T, want string, got ...any) {
	t.Helper()

	if printed := fmt.Sprintln(got...); printed != want+"\n" {
		t.Errorf("got  %swant %s", printed, want)
	}
}

// canceled is a context that a query refuses.
func canceled(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	return ctx
}
