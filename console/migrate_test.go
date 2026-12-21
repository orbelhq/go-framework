package console_test

import (
	"encoding/json"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

const createUsers = "CREATE TABLE users (id INTEGER);"

// migration creates database/migrations/0001_create_users.sql in a new project on SQLite.
func migration(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("DATABASE_URL", "sqlite:database.sqlite")

	out, code := run(t, []string{"make", "migration", "create_users"}, nil)
	if code != 0 || out != "Created: database/migrations/0001_create_users.sql\n" {
		t.Fatalf("make migration = %d %s", code, out)
	}

	file(t, "database/migrations/0001_create_users.sql", createUsers)
}

func TestMigrateAppliesAMigrationOnce(t *testing.T) {
	migration(t)

	if out, code := run(t, []string{"migrate"}, nil); code != 0 || out != "Applied: 0001_create_users.sql\n" {
		t.Errorf("migrate = %d %s", code, out)
	}

	if out, _ := run(t, []string{"migrate"}, nil); out != "Nothing to migrate.\n" {
		t.Errorf("migrate again = %s", out)
	}

	if out, _ := run(t, []string{"migrate", "-json"}, nil); out != `{"applied":[]}`+"\n" {
		t.Errorf("migrate -json = %s", out)
	}
}

func TestMigrateStatusListsTheMigrations(t *testing.T) {
	migration(t)

	if out, _ := run(t, []string{"migrate", "status"}, nil); !strings.Contains(out, "0001_create_users.sql  pending") {
		t.Errorf("migrate status = %s", out)
	}

	if _, code := run(t, []string{"migrate"}, nil); code != 0 {
		t.Fatalf("migrate = %d", code)
	}

	out, _ := run(t, []string{"migrate", "status", "-json"}, nil)
	if !strings.Contains(out, `"name":"0001_create_users.sql","applied_at":"20`) {
		t.Errorf("migrate status -json = %s", out)
	}
}

func TestMakeMigrationAnswersInJSON(t *testing.T) {
	t.Chdir(t.TempDir())

	out, _ := run(t, []string{"make", "migration", "-json", "create_posts"}, nil)
	if !strings.Contains(out, `"created"`) {
		t.Errorf("make migration -json = %s", out)
	}
}

func TestMigrationErrorsExitWithTheirCode(t *testing.T) {
	t.Chdir(t.TempDir())
	// The migrations folder is a file: the migrations cannot be listed.
	file(t, "database/migrations", "")

	for _, test := range []struct {
		database string
		args     []string
		code     int
	}{
		{"", []string{"migrate"}, 1},
		{"", []string{"migrate", "status"}, 1},
		{"", []string{"make", "migration"}, 2},
		{"", []string{"make", "migration", "Bad Name"}, 1},
		{"sqlite:database.sqlite", []string{"migrate"}, 1},
		{"sqlite:database.sqlite", []string{"migrate", "status"}, 1},
	} {
		t.Setenv("DATABASE_URL", test.database)

		if out, code := run(t, test.args, nil); code != test.code {
			t.Errorf("%v with DATABASE_URL=%q = %d %s, want %d", test.args, test.database, code, out, test.code)
		}
	}
}

func TestMigrateNeedsADatabase(t *testing.T) {
	t.Chdir(t.TempDir())

	if out, _ := run(t, []string{"migrate"}, nil); !strings.HasPrefix(out, "no database: set DATABASE_URL") {
		t.Errorf("migrate = %s", out)
	}
}

func TestAMigrationThatFailsListsTheOnesAppliedBeforeIt(t *testing.T) {
	migration(t)
	file(t, "database/migrations/0002_broken.sql", "CREATE TABLE nope (;")

	var printed struct {
		Applied []string `json:"applied"`
		Error   string   `json:"error"`
	}

	out, code := run(t, []string{"migrate", "-json"}, nil)

	if err := json.Unmarshal([]byte(out), &printed); err != nil || code != 1 || len(printed.Applied) != 1 ||
		!strings.HasPrefix(printed.Error, "0002_broken.sql") {
		t.Errorf("migrate -json = %d %s", code, out)
	}
}
