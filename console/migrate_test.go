package console_test

import (
	"reflect"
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
	expectOutput(t, []string{"migrate"}, 0, "Applied: 0001_create_users.sql\n")
	expectOutput(t, []string{"migrate"}, 0, "Nothing to migrate.\n")
	expectOutput(t, []string{"migrate", "-json"}, 0, `{"applied":[]}`+"\n")
}

func TestMigrateStatusListsTheMigrations(t *testing.T) {
	migration(t)
	expect(t, []string{"migrate", "status"}, nil, 0, "0001_create_users.sql  pending")
	expect(t, []string{"migrate"}, nil, 0)
	expect(t, []string{"migrate", "status", "-json"}, nil, 0, `"name":"0001_create_users.sql","applied_at":"20`)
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
		{"", []string{"migrate"}, 1}, {"", []string{"migrate", "status"}, 1}, {"", []string{"make", "migration"}, 2},
		{"", []string{"make", "migration", "Bad Name"}, 1}, {"sqlite:database.sqlite", []string{"migrate"}, 1},
		{"sqlite:database.sqlite", []string{"migrate", "status"}, 1},
	} {
		t.Setenv("DATABASE_URL", test.database)
		expect(t, test.args, nil, test.code)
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
	decode(t, out, &printed)

	got := []any{code, printed.Applied, strings.HasPrefix(printed.Error, "0002_broken.sql")}
	if !reflect.DeepEqual(got, []any{1, []string{"0001_create_users.sql"}, true}) {
		t.Errorf("migrate -json = %d %s", code, out)
	}
}
