package console_test

import "testing"

// seededProject is the folder of a project whose database holds the rows of the seeds.
func seededProject(t *testing.T) {
	t.Helper()
	emptyFolder(t)
	t.Setenv("APP_ENV", "local")
	file(t, "database/migrations/0001_create_users.sql", createUsers)
	command("migrate").passes(t)
	command("db seed").on(seeding(seedUsers)).passes(t)
}

func TestDbResetErasesTheRowsAndAppliesTheMigrations(t *testing.T) {
	seededProject(t)
	command("db reset").passes(t, "^Erased the database.\nApplied: 0001_create_users.sql\n$")
	command("db reset --json").passes(t, `^{"applied":["0001_create_users.sql"]}`+"\n$")
	command("db seed").on(seeding(seedUsers)).passes(t, "^Seeded users: 3 rows\n$")
}

func TestDbResetIsRefusedOutOfTheEnvironmentsOfADeveloper(t *testing.T) {
	seededProject(t)

	for environment, shown := range map[string]string{"": "production", "production": "production", "Local": "Local"} {
		t.Setenv("APP_ENV", environment)
		command("db reset").fails(t, 1, `APP_ENV=local, development or testing only, not "`+shown+`"`)
	}

	command("migrate").passes(t, "^Nothing to migrate.\n$")
}

func TestDbResetReportsWhatItCannotDo(t *testing.T) {
	seededProject(t)
	file(t, "database/migrations/0002_broken.sql", "CREATE TABLE nope (;")
	command("db reset --json").fails(t, 1)
	command("migrate status").passes(t, "0001_create_users.sql  20", "0002_broken.sql        pending")
	t.Setenv("DATABASE_URL", "oracle:x")
	command("db reset").fails(t, 1, "DATABASE_URL")
	t.Setenv("PORT", "x")
	command("db reset").fails(t, 1, "PORT")
}
