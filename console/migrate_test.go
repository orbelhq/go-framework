package console_test

import (
	"os"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

const createUsers = "CREATE TABLE users (id INTEGER);"

func TestMigrationsAreCreatedAppliedAndListed(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DB_CONNECTION", "sqlite")
	t.Setenv("DB_DATABASE", "database.sqlite")

	out, code := run(t, []string{"make:migration", "create_users"}, nil)

	if code != 0 || out != "Created: database/migrations/0001_create_users.sql\n" {
		t.Fatalf("make:migration = %d %s", code, out)
	}

	if err := os.WriteFile("database/migrations/0001_create_users.sql", []byte(createUsers), 0o600); err != nil {
		t.Fatal(err)
	}

	if out, _ := run(t, []string{"migrate:status"}, nil); !strings.Contains(out, "0001_create_users.sql  pending") {
		t.Errorf("migrate:status = %s", out)
	}

	if out, code := run(t, []string{"migrate"}, nil); code != 0 || out != "Applied: 0001_create_users.sql\n" {
		t.Errorf("migrate = %d %s", code, out)
	}

	if out, _ := run(t, []string{"migrate", "--json"}, nil); out != `{"applied":[]}`+"\n" {
		t.Errorf("migrate --json = %s", out)
	}

	if out, _ := run(t, []string{"migrate"}, nil); out != "Nothing to migrate.\n" {
		t.Errorf("migrate again = %s", out)
	}

	status, _ := run(t, []string{"migrate:status", "--json"}, nil)

	if !strings.Contains(status, `"name":"0001_create_users.sql","applied_at":"20`) {
		t.Errorf("migrate:status --json = %s", status)
	}
}

func TestMigrationErrorsExitWithOne(t *testing.T) {
	t.Chdir(t.TempDir())

	if out, code := run(t, []string{"migrate"}, nil); code != 1 || !strings.HasPrefix(out, "No database: set DB_CONNECTION") {
		t.Errorf("migrate = %d %s", code, out)
	}

	if _, code := run(t, []string{"migrate:status"}, nil); code != 1 {
		t.Errorf("migrate:status = %d", code)
	}

	if _, code := run(t, []string{"make:migration"}, nil); code != 2 {
		t.Errorf("make:migration = %d", code)
	}

	if _, code := run(t, []string{"make:migration", "Bad Name"}, nil); code != 1 {
		t.Errorf("make:migration Bad Name = %d", code)
	}

	if out, _ := run(t, []string{"make:migration", "create_posts", "--json"}, nil); !strings.Contains(out, `"created"`) {
		t.Errorf("make:migration --json = %s", out)
	}

	t.Setenv("DB_CONNECTION", "sqlite")
	t.Setenv("DB_DATABASE", "missing/database.sqlite")

	if _, code := run(t, []string{"migrate"}, nil); code != 1 {
		t.Errorf("migrate on a missing folder = %d", code)
	}

	if _, code := run(t, []string{"migrate:status"}, nil); code != 1 {
		t.Errorf("migrate:status on a missing folder = %d", code)
	}
}
