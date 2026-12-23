package console_test

import (
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
)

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

func TestTheTableOfTheIdempotentRoutesIsWrittenForTheDatabase(t *testing.T) {
	for url, want := range map[string]string{
		"sqlite:shop.sqlite": "\n    response TEXT NOT NULL\n);\nCREATE INDEX idempotency_keys_expires_at ON",
		"mysql://localhost/shop": "\n    response MEDIUMTEXT NOT NULL,\n" +
			"    INDEX idempotency_keys_expires_at (expires_at)\n);\n",
	} {
		emptyFolder(t)
		t.Setenv("DATABASE_URL", url)
		command("make migration idempotency").passes(t,
			"^Created: database/migrations/0001_create_idempotency_keys.sql\nCreate its table: orbel migrate\n$")
		holds(t, "database/migrations/0001_create_idempotency_keys.sql", "CREATE TABLE idempotency_keys (", want)
	}
}

func TestMigrateCreatesTheTableThatTheAPINeedsToStart(t *testing.T) {
	emptyFolder(t)

	once := func(app *orbel.App) { app.Routes(orbel.Routes{orbel.Post("/pay", show).Idempotent()}) }

	command("routes").on(once).fails(t, 1, "POST /pay is Idempotent", "orbel make migration idempotency")
	command("make migration idempotency").on(once).passes(t)
	command("make migration idempotency").on(once).fails(t, 1, "0001_create_idempotency_keys.sql exists already")
	command("migrate").on(once).passes(t, "^Applied: 0001_create_idempotency_keys.sql\n$")
	command("migrate status").on(once).passes(t, "0001_create_idempotency_keys.sql  20")
	command("routes").on(once).passes(t, "/pay")
}

func TestATableOfTheIdempotentRoutesThatCannotBeWrittenIsAnError(t *testing.T) {
	emptyFolder(t)
	file(t, "database/migrations", "")
	command("make migration idempotency").fails(t, 1, "database/migrations")

	for _, line := range []string{"make migration idempotency", "migrate", "migrate status"} {
		t.Setenv("DATABASE_URL", "oracle:x")
		command(line).fails(t, 1, "DATABASE_URL")
		t.Setenv("PORT", "x")
		command(line).fails(t, 1, "PORT")
		t.Setenv("PORT", "80")
	}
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
