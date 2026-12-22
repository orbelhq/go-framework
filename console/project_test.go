package console_test

import (
	"context"
	"fmt"
	"maps"
	"os/exec"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/store"
)

func TestAboutShowsTheVersions(t *testing.T) {
	expect(t, []string{"about", "-json"}, nil, 0, `"orbel":"`+orbel.Version+`"`, `"database":"none"`)
	expect(t, []string{"about"}, nil, 0, "debug        no")
}

func TestAboutNamesTheDatabase(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DATABASE_URL", "sqlite:database.sqlite")

	if out, code := run(t, []string{"about", "-json"}, nil); code != 0 || !strings.Contains(out, `"database":"sqlite"`) {
		t.Errorf("about = %d %s", code, out)
	}
}

func seeded(t *testing.T, args []string, seeds ...func(context.Context, *store.Seeder) error) (string, int) {
	t.Helper()

	app := built(t, orbel.New)
	app.AddSeeds(seeds...)

	return runOn(t, app, args, nil)
}

// user is a row of the seeds of the tests, in the table users.
type user struct {
	Name string `json:"name"`
	Rank int    `json:"rank"`
}

// seedUsers fills the table users with 3 rows.
func seedUsers(ctx context.Context, seed *store.Seeder) error {
	return seed.Table(ctx, "users", 3, func(fake *store.Fake, n int) any {
		return user{Name: fake.Name(), Rank: n}
	})
}

func TestDbSeedFillsTheTables(t *testing.T) {
	app := built(t, orbel.New)
	app.AddSeeds(seedUsers)
	expectOutputOn(t, app, []string{"db", "seed"}, 0, "Seeded users: 3 rows\n")
	expectOutputOn(t, app, []string{"db", "seed", "-json"}, 0, `{"seeded":{"users":3}}`+"\n")

	page, _ := store.NewTable[user](app.Storage()).Paginate(t.Context(), store.PageRequest{Number: 1, Size: 10}, nil)
	if page.Total != 6 {
		t.Errorf("total = %d, want 6", page.Total)
	}
}

func TestDbSeedWithoutSeeds(t *testing.T) {
	out, code := seeded(t, []string{"db", "seed"})

	if code != 0 || !strings.HasPrefix(out, "Nothing to seed") {
		t.Errorf("db seed = %d %s", code, out)
	}
}

func TestDbSeedStopsAtTheFirstError(t *testing.T) {
	broken := func(ctx context.Context, seed *store.Seeder) error {
		return seed.Table(ctx, "users", 2, func(*store.Fake, int) any { return map[string]any{"bad": make(chan int)} })
	}
	calls := 0
	counted := func(context.Context, *store.Seeder) error {
		calls++

		return nil
	}

	if _, code := seeded(t, []string{"db", "seed"}, broken, counted); code != 1 || calls != 0 {
		t.Errorf("db seed = %d, %d later seeds ran", code, calls)
	}
}

// compose runs docker compose: it keeps the command line and answers done with the exit code 3.
type compose struct {
	ran string
}

func (c *compose) run(process *exec.Cmd) (string, int) {
	c.ran = strings.Join(process.Args, " ")

	return "done\n", 3
}

func TestComposeCommandsRunDockerCompose(t *testing.T) {
	want := map[string]string{
		"up":   "docker compose up --build --detach --wait: 3 done\n",
		"down": "docker compose down: 3 done\n",
		"logs": "docker compose logs --follow: 3 done\n",
	}
	got := map[string]string{}

	for command := range want {
		got[command] = composed(t, command)
	}

	if !maps.Equal(got, want) {
		t.Errorf("orbel up, down, logs = %q, want %q", got, want)
	}
}

// composed runs the command and tells the command line it ran, its exit code and its output.
func composed(t *testing.T, command string) string {
	t.Helper()

	docker := &compose{}
	out, code := run(t, []string{command}, docker.run)

	return fmt.Sprintf("%s: %d %s", docker.ran, code, out)
}

func TestAboutShowsDebugAsYes(t *testing.T) {
	debug := built(t, func(cfg orbel.Config) (*orbel.App, error) {
		cfg.Debug = true

		return app(cfg)
	})

	if out, code := runOn(t, debug, []string{"about"}, nil); code != 0 || !strings.Contains(out, "debug        yes") {
		t.Errorf("about = %d %s", code, out)
	}
}

func TestAComposeCommandThatPassesShowsItsOutput(t *testing.T) {
	passing := func(*exec.Cmd) (string, int) { return "started\n", 0 }

	if out, code := run(t, []string{"up", "-json"}, passing); code != 0 || out != `{"output":"started\n"}`+"\n" {
		t.Errorf("up -json = %d %s", code, out)
	}
}
