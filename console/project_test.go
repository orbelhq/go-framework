package console_test

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/store"
)

func TestAboutShowsTheVersionsAndTheSettings(t *testing.T) {
	emptyFolder(t)
	command("about --json").passes(t, `"orbel":"`+orbel.Version+`"`, `"database":"sqlite"`, `"routes":2`)
	command("about").passes(t, "debug        no\n")
	t.Setenv("APP_ENV", "local")
	t.Setenv("APP_DEBUG", "true")
	command("about").passes(t, "debug        yes\n")
}

// user is a row of the seeds of the tests, in the table users.
type user struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// seeding is an API with the seeds.
func seeding(seeds ...orbel.Seed) func(app *orbel.App) {
	return func(app *orbel.App) { app.Seeds(seeds...) }
}

// seedUsers makes the table users and fills it with 3 rows.
func seedUsers(ctx context.Context, seed *store.Seeder) error {
	table := store.NewTable[user](seed.Storage())

	return seed.Add("users", 3, func(fake *store.Fake, _ int) error {
		_, err := table.Create(ctx, user{Name: fake.Name()})

		return err
	})
}

func TestDbSeedFillsTheTables(t *testing.T) {
	emptyFolder(t)
	file(t, "database/migrations/0001_create_users.sql", createUsers)
	command("migrate").passes(t)
	command("db seed").on(seeding(seedUsers)).passes(t, "^Seeded users: 3 rows\n$")
	command("db seed --json").on(seeding(seedUsers)).passes(t, `^{"seeded":{"users":3}}`+"\n$")
	command("db seed").passes(t, "Nothing to seed: write a seed with orbel make seed users.")
}

func TestDbSeedReportsASeedThatFails(t *testing.T) {
	emptyFolder(t)

	failing := func(context.Context, *store.Seeder) error { return errors.New("no rows today") }
	command("db seed").on(seeding(failing)).fails(t, 1, "no rows today")
}

func TestComposeCommandsRunDockerCompose(t *testing.T) {
	emptyFolder(t)

	for name, line := range map[string]string{
		"up": "docker compose up --build --detach --wait", "down": "docker compose down",
		"logs": "docker compose logs --follow",
	} {
		echo := func(process *exec.Cmd) (string, int) { return strings.Join(process.Args, " "), 0 }
		command(name).through(echo).passes(t, "^"+line+"$")
	}
}

func TestAComposeCommandThatFailsKeepsItsExitCode(t *testing.T) {
	emptyFolder(t)

	docker := func(*exec.Cmd) (string, int) { return "no compose.yaml\n", 3 }
	got := command("up --json").through(docker).run(t)
	got.prints(t, `^{"output":"no compose.yaml\n"}`+"\n$")

	if got.code != 3 {
		t.Errorf("up = %d, want 3", got.code)
	}
}
