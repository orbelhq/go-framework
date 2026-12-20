package console

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
	"text/tabwriter"

	orbel "github.com/orbelhq/go-framework"
)

func runAbout(_ context.Context, c *Console) int {
	about := map[string]any{
		"orbel": orbel.Version, "go": runtime.Version(), "environment": c.app.Env.Get("APP_ENV", "production"),
		"debug": c.app.Debug, "database": cmp.Or(c.app.Dialect, "none"), "routes": len(c.app.Routes()),
	}

	if c.json {
		return c.print(about)
	}

	table := tabwriter.NewWriter(c.out, 0, 0, 2, ' ', 0)

	for _, name := range []string{"orbel", "go", "environment", "debug", "database", "routes"} {
		value := about[name]

		if debug, ok := value.(bool); ok {
			value = map[bool]string{true: "yes", false: "no"}[debug]
		}

		fmt.Fprintf(table, "%s\t%v\n", name, value)
	}

	_ = table.Flush()

	return 0
}

func runSeed(ctx context.Context, c *Console) int {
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
		c.line("Nothing to seed: add a seed with app.Seeds(...) in routes/api.go.")

		return 0
	}

	c.line("Seeded %s", strings.Join(lines, ", "))

	return 0
}

// compose runs docker compose with the action and the other arguments: orbel logs -f api.
func compose(action string) func(ctx context.Context, c *Console) int {
	return func(ctx context.Context, c *Console) int {
		return c.stream(ctx, "docker", append([]string{"compose", action}, c.args[1:]...)...)
	}
}
