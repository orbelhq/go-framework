package console_test

import (
	"bytes"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/console"
	"github.com/orbelhq/go-framework/data"
)

func TestAboutShowsTheVersions(t *testing.T) {
	out, code := run([]string{"about", "--json"}, nil)

	if code != 0 || !strings.Contains(out, `"orbel":"`+orbel.Version+`"`) || !strings.Contains(out, `"database":"none"`) {
		t.Errorf("about = %d %s", code, out)
	}

	if text, _ := run([]string{"about"}, nil); !strings.Contains(text, "debug        no") {
		t.Errorf("table = %s", text)
	}
}

func seeded(t *testing.T, args []string, seeds ...func(*data.Seeder)) (string, int) {
	t.Helper()
	t.Setenv("STORAGE_PATH", t.TempDir())

	var out bytes.Buffer

	app := orbel.New()
	app.Seeds(seeds...)

	code := console.New(app, args, &out, nil).Run()

	return out.String(), code
}

func TestDbSeedFillsTheTables(t *testing.T) {
	users := func(seed *data.Seeder) {
		seed.Table("users", 3, func(fake *data.Fake, n int) data.Row {
			return data.Row{"name": fake.Name(), "rank": n}
		})
	}
	var out bytes.Buffer

	t.Setenv("STORAGE_PATH", t.TempDir())
	app := orbel.New()
	app.Seeds(users)

	if code := console.New(app, []string{"db:seed"}, &out, nil).Run(); code != 0 || out.String() != "Seeded users: 3 rows\n" {
		t.Errorf("db:seed = %d %s", code, out.String())
	}

	out.Reset()

	if console.New(app, []string{"db:seed", "--json"}, &out, nil).Run(); out.String() != `{"seeded":{"users":3}}`+"\n" {
		t.Errorf("db:seed --json = %s", out.String())
	}

	if page, _ := app.Storage.Table("users").Paginate(data.Page{Number: 1, Size: 10}, nil); page.Total != 6 {
		t.Errorf("total = %d", page.Total)
	}
}

func TestDbSeedWithoutSeeds(t *testing.T) {
	out, code := seeded(t, []string{"db:seed"})

	if code != 0 || !strings.HasPrefix(out, "Nothing to seed") {
		t.Errorf("db:seed = %d %s", code, out)
	}
}

func TestDbSeedStopsAtTheFirstError(t *testing.T) {
	broken := func(seed *data.Seeder) {
		seed.Table("users", 2, func(*data.Fake, int) data.Row { return data.Row{"bad": make(chan int)} })
	}
	calls := 0
	counted := func(*data.Seeder) { calls++ }

	if _, code := seeded(t, []string{"db:seed"}, broken, counted); code != 1 || calls != 0 {
		t.Errorf("db:seed = %d, %d later seeds ran", code, calls)
	}
}

func TestComposeCommandsRunDockerCompose(t *testing.T) {
	var ran string

	runner := func(name string, args ...string) (string, int) {
		ran = name + " " + strings.Join(args, " ")

		return "done\n", 3
	}

	out, code := run([]string{"logs", "-f", "api"}, runner)

	if ran != "docker compose logs -f api" || out != "done\n" || code != 3 {
		t.Errorf("ran %q, %d %s", ran, code, out)
	}
}
