package console

import (
	"context"
	"fmt"
	"maps"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"

	orbel "github.com/orbelhq/go-framework"
)

// about is the result of orbel about.
type about struct {
	Orbel       string `json:"orbel"`
	Go          string `json:"go"`
	Environment string `json:"environment"`
	Debug       bool   `json:"debug"`
	Database    string `json:"database"`
	Routes      int    `json:"routes"`
}

func (a about) text() string {
	debug := "no"

	if a.Debug {
		debug = "yes"
	}

	return table([][]string{
		{"orbel", a.Orbel}, {"go", a.Go}, {"environment", a.Environment}, {"debug", debug},
		{"database", a.Database}, {"routes", strconv.Itoa(a.Routes)},
	})
}

func runAbout(_ context.Context, c *cli) (result, error) {
	return about{
		Orbel: orbel.Version, Go: runtime.Version(), Environment: c.app.Config().Environment,
		Debug: c.app.Config().Debug, Database: databaseName(c.app),
		Routes: len(slices.Collect(c.app.Routes())),
	}, nil
}

// seeded is the result of orbel db seed: the rows of each table.
type seeded struct {
	Seeded map[string]int `json:"seeded"`
}

func (s seeded) text() string {
	if len(s.Seeded) == 0 {
		return lines("Nothing to seed: add a seed with app.AddSeeds(...) in routes/api.go.")
	}

	var counts []string

	for _, table := range slices.Sorted(maps.Keys(s.Seeded)) {
		counts = append(counts, fmt.Sprintf("%s: %d rows", table, s.Seeded[table]))
	}

	return lines("Seeded " + strings.Join(counts, ", "))
}

func runSeed(ctx context.Context, c *cli) (result, error) {
	counts, err := c.app.Seed(ctx)
	if err != nil {
		return nil, err
	}

	return seeded{Seeded: counts}, nil
}

// The Docker commands run docker compose on the compose.yaml of the project; any other use of the services goes
// through docker compose itself.
func runUp(ctx context.Context, c *cli) (result, error) {
	return c.stream(exec.CommandContext(ctx, "docker", "compose", "up", "--build", "--detach", "--wait"))
}

func runDown(ctx context.Context, c *cli) (result, error) {
	return c.stream(exec.CommandContext(ctx, "docker", "compose", "down"))
}

func runLogs(ctx context.Context, c *cli) (result, error) {
	return c.stream(exec.CommandContext(ctx, "docker", "compose", "logs", "--follow"))
}

// databaseName is the dialect of the database of the API, or none without one.
func databaseName(app *orbel.App) string {
	if dialect := app.Dialect(); dialect != nil {
		return dialect.Name()
	}

	return "none"
}

// taken is the first of the files that the project has already, "" when it has none.
func (p project) taken(files ...string) string {
	index := slices.IndexFunc(files, p.exists)
	if index < 0 {
		return ""
	}

	return files[index]
}
