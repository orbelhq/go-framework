package console_test

import "testing"

const createUsers = "CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL);"

func TestMigrateAppliesAMigrationOnce(t *testing.T) {
	emptyFolder(t)
	command("make migration create_users").passes(t, "^Created: database/migrations/0001_create_users.sql\n$")
	file(t, "database/migrations/0001_create_users.sql", createUsers)
	command("migrate status").passes(t, "MIGRATION              APPLIED AT\n0001_create_users.sql  pending\n")
	command("migrate").passes(t, "^Applied: 0001_create_users.sql\n$")
	command("migrate").passes(t, "^Nothing to migrate.\n$")
	command("migrate --json").passes(t, `^{"applied":[]}`+"\n$")
	command("migrate status --json").passes(t, `"name":"0001_create_users.sql","applied_at":"20`)
}

func TestMigrationsThatCannotBeListedAreAnError(t *testing.T) {
	emptyFolder(t)
	file(t, "database/migrations", "")
	command("migrate").fails(t, 1, "database/migrations")
	command("migrate status").fails(t, 1, "database/migrations")
	command("make migration create_users").fails(t, 1, "database/migrations")
	command("make migration Bad-Name").fails(t, 1, "snake_case")
	command("make migration").fails(t, 2, "usage: orbel make migration <name>")
}

func TestAMigrationThatFailsListsTheOnesAppliedBeforeIt(t *testing.T) {
	emptyFolder(t)
	file(t, "database/migrations/0001_create_users.sql", createUsers)
	file(t, "database/migrations/0002_broken.sql", "CREATE TABLE nope (;")

	var printed struct {
		Applied []string `json:"applied"`
		Error   string   `json:"error"`
	}

	got := command("migrate --json").run(t)
	got.decode(t, &printed)
	got.prints(t, `"error":"0002_broken.sql: `)

	if got.code != 1 || len(printed.Applied) != 1 {
		t.Errorf("migrate = %d, applied %v, want 1 and the first migration", got.code, printed.Applied)
	}
}
