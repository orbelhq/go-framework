package console_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/console"
	"github.com/orbelhq/go-framework/data"
)

func TestAboutShowsTheVersions(t *testing.T) {
	out, code := run(t, []string{"about", "-json"}, nil)

	if code != 0 || !strings.Contains(out, `"orbel":"`+orbel.Version+`"`) || !strings.Contains(out, `"database":"none"`) {
		t.Errorf("about = %d %s", code, out)
	}

	if text, _ := run(t, []string{"about"}, nil); !strings.Contains(text, "debug        no") {
		t.Errorf("table = %s", text)
	}
}

func seeded(t *testing.T, args []string, seeds ...func(context.Context, *data.Seeder)) (string, int) {
	t.Helper()
	t.Setenv("STORAGE_PATH", t.TempDir())

	var out bytes.Buffer

	app := built(t, orbel.New)
	app.Seeds(seeds...)

	code := console.New(app, args, &out, nil).Run(t.Context())

	return out.String(), code
}

// user is a row of the seeds of the tests, in the table users.
type user struct {
	Name string `json:"name"`
	Rank int    `json:"rank"`
}

func TestDbSeedFillsTheTables(t *testing.T) {
	users := func(ctx context.Context, seed *data.Seeder) {
		seed.Table(ctx, "users", 3, func(fake *data.Fake, n int) any {
			return user{Name: fake.Name(), Rank: n}
		})
	}
	var out bytes.Buffer

	t.Setenv("STORAGE_PATH", t.TempDir())
	app := built(t, orbel.New)
	app.Seeds(users)

	if code := console.New(app, []string{"db", "seed"}, &out, nil).Run(t.Context()); code != 0 || out.String() != "Seeded users: 3 rows\n" {
		t.Errorf("db:seed = %d %s", code, out.String())
	}

	out.Reset()

	if console.New(app, []string{"db", "seed", "-json"}, &out, nil).Run(t.Context()); out.String() != `{"seeded":{"users":3}}`+"\n" {
		t.Errorf("db:seed --json = %s", out.String())
	}

	if page, _ := data.NewStore[user](app.Storage).Paginate(t.Context(), data.Page{Number: 1, Size: 10}, nil); page.Total != 6 {
		t.Errorf("total = %d", page.Total)
	}
}

func TestDbSeedWithoutSeeds(t *testing.T) {
	out, code := seeded(t, []string{"db", "seed"})

	if code != 0 || !strings.HasPrefix(out, "Nothing to seed") {
		t.Errorf("db:seed = %d %s", code, out)
	}
}

func TestDbSeedStopsAtTheFirstError(t *testing.T) {
	broken := func(ctx context.Context, seed *data.Seeder) {
		seed.Table(ctx, "users", 2, func(*data.Fake, int) any { return map[string]any{"bad": make(chan int)} })
	}
	calls := 0
	counted := func(context.Context, *data.Seeder) { calls++ }

	if _, code := seeded(t, []string{"db", "seed"}, broken, counted); code != 1 || calls != 0 {
		t.Errorf("db:seed = %d, %d later seeds ran", code, calls)
	}
}

func TestComposeCommandsRunDockerCompose(t *testing.T) {
	var ran string

	runner := func(_ context.Context, name string, args ...string) (string, int) {
		ran = name + " " + strings.Join(args, " ")

		return "done\n", 3
	}

	out, code := run(t, []string{"logs", "-f", "api"}, runner)

	if ran != "docker compose logs -f api" || out != "done\n" || code != 3 {
		t.Errorf("ran %q, %d %s", ran, code, out)
	}
}
