package console

import (
	"context"
	"fmt"
	"maps"
	"os/exec"
	"runtime"
	"slices"
	"strings"

	orbel "github.com/orbelhq/go-framework"
)

func runAbout(_ context.Context, c *cli) int {
	about := map[string]any{
		"orbel": orbel.Version, "go": runtime.Version(), "environment": c.app.Config().Environment,
		"debug": c.app.Config().Debug, "database": databaseName(c.app),
		"routes": len(slices.Collect(c.app.Routes())),
	}

	if c.json {
		return c.print(about)
	}

	var rows [][]string

	for _, name := range []string{"orbel", "go", "environment", "debug", "database", "routes"} {
		value := about[name]

		if debug, ok := value.(bool); ok {
			value = map[bool]string{true: "yes", false: "no"}[debug]
		}

		rows = append(rows, []string{name, fmt.Sprint(value)})
	}

	c.table(rows)

	return 0
}

func runSeed(ctx context.Context, c *cli) int {
	counts, err := c.app.Seed(ctx)
	if err != nil {
		c.line("%v", err)

		return 1
	}

	if c.json {
		return c.print(map[string]map[string]int{"seeded": counts})
	}

	var lines []string

	for _, table := range slices.Sorted(maps.Keys(counts)) {
		lines = append(lines, fmt.Sprintf("%s: %d rows", table, counts[table]))
	}

	if len(lines) == 0 {
		c.line("Nothing to seed: add a seed with app.AddSeeds(...) in routes/api.go.")

		return 0
	}

	c.line("Seeded %s", strings.Join(lines, ", "))

	return 0
}

// The Docker commands run docker compose on the compose.yaml of the project; any other use of the services goes
// through docker compose itself.
func runUp(ctx context.Context, c *cli) int {
	return c.stream(exec.CommandContext(ctx, "docker", "compose", "up", "--build", "--detach", "--wait"))
}

func runDown(ctx context.Context, c *cli) int {
	return c.stream(exec.CommandContext(ctx, "docker", "compose", "down"))
}

func runLogs(ctx context.Context, c *cli) int {
	return c.stream(exec.CommandContext(ctx, "docker", "compose", "logs", "--follow"))
}

// databaseName is the dialect of the database of the API, or none without one.
func databaseName(app *orbel.App) string {
	if dialect := app.Dialect(); dialect != nil {
		return dialect.Name()
	}

	return "none"
}
