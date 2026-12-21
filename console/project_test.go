package console_test

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/console"
	"github.com/orbelhq/go-framework/store"
)

func TestAboutShowsTheVersions(t *testing.T) {
	out, code := run(t, []string{"about", "-json"}, nil)

	if code != 0 || !strings.Contains(out, `"orbel":"`+orbel.Version+`"`) ||
		!strings.Contains(out, `"database":"none"`) {
		t.Errorf("about = %d %s", code, out)
	}

	if text, _ := run(t, []string{"about"}, nil); !strings.Contains(text, "debug        no") {
		t.Errorf("table = %s", text)
	}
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

	var out bytes.Buffer

	app := built(t, orbel.New)
	app.AddSeeds(seeds...)

	code := console.New(app, args, &out, nil).Run(t.Context())

	return out.String(), code
}

// user is a row of the seeds of the tests, in the table users.
type user struct {
	Name string `json:"name"`
	Rank int    `json:"rank"`
}

func TestDbSeedFillsTheTables(t *testing.T) {
	users := func(ctx context.Context, seed *store.Seeder) error {
		return seed.Table(ctx, "users", 3, func(fake *store.Fake, n int) any {
			return user{Name: fake.Name(), Rank: n}
		})
	}
	var out bytes.Buffer

	app := built(t, orbel.New)
	app.AddSeeds(users)

	if code := console.New(app, []string{"db", "seed"}, &out, nil).Run(t.Context()); code != 0 ||
		out.String() != "Seeded users: 3 rows\n" {
		t.Errorf("db seed = %d %s", code, out.String())
	}

	out.Reset()

	console.New(app, []string{"db", "seed", "-json"}, &out, nil).Run(t.Context())
	if out.String() != `{"seeded":{"users":3}}`+"\n" {
		t.Errorf("db seed -json = %s", out.String())
	}

	page, _ := store.NewTable[user](app.Storage()).Paginate(t.Context(), store.PageRequest{Number: 1, Size: 10}, nil)
	if page.Total != 6 {
		t.Errorf("total = %d", page.Total)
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

func TestComposeCommandsRunDockerCompose(t *testing.T) {
	var ran string

	runner := func(process *exec.Cmd) (string, int) {
		ran = strings.Join(process.Args, " ")

		return "done\n", 3
	}

	for _, test := range []struct{ command, want string }{
		{command: "up", want: "docker compose up --build --detach --wait"},
		{command: "down", want: "docker compose down"},
		{command: "logs", want: "docker compose logs --follow"},
	} {
		if out, code := run(t, []string{test.command}, runner); ran != test.want || out != "done\n" || code != 3 {
			t.Errorf("orbel %s ran %q, %d %s, want %q", test.command, ran, code, out, test.want)
		}
	}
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
