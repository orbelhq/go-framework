package console

import (
	"context"
	"os/exec"
	"runtime"
	"slices"
	"strconv"

	orbel "github.com/orbelhq/go-framework/v2"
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
	cfg := c.app.Config()

	return about{
		Orbel: orbel.Version, Go: runtime.Version(), Environment: cfg.Environment,
		Debug: cfg.Debug, Database: c.app.DB().Dialect.Name(),
		Routes: len(slices.Collect(c.app.Endpoints())),
	}, nil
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
