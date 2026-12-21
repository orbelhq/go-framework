// Package console is the orbel command of a project: go run ./cmd/orbel routes. Every command prints JSON with
// --json, and exits with 0 on success, 1 on failure and 2 on a usage error.
package console

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"text/tabwriter"

	orbel "github.com/orbelhq/go-framework"
)

type command struct {
	name        string
	description string
	run         func(ctx context.Context, c *cli) int
}

// cli runs the commands of one API.
type cli struct {
	app    *orbel.App
	args   []string
	json   bool
	in     io.Reader
	out    io.Writer
	runner processRunner
	// streams runs the processes that use the terminal, such as docker compose logs -f.
	streams processRunner
}

// Run builds the API, runs the command named by the first argument and returns the exit code:
// os.Exit(console.Run(routes.API, os.Args[1:])). An interrupt cancels the command.
func Run(build func() (*orbel.App, error), args []string) int {
	app, err := build()

	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	console := newCLI(app, args, os.Stdout, execRunner)
	console.streams = streamRunner

	return console.Run(ctx)
}

// newCLI returns a console that writes to out and runs processes with runner.
func newCLI(app *orbel.App, args []string, out io.Writer, runner processRunner) *cli {
	json := slices.Contains(args, "--json")
	args = slices.DeleteFunc(slices.Clone(args), func(arg string) bool { return arg == "--json" })

	return &cli{app: app, args: args, json: json, in: os.Stdin, out: out, runner: runner, streams: runner}
}

func (c *cli) stream(ctx context.Context, name string, args ...string) int {
	output, code := c.streams(ctx, name, args...)
	fmt.Fprintf(c.out, "%s", output)

	return code
}

func commands() []command {
	return []command{
		{"about", "Show the versions and settings of the project", runAbout},
		{"ai:install", "Copy the skills of .ai/skills to .claude/skills and .agents/skills", runAIInstall},
		{"cache:clear", "Delete every entry of the cache (storage/cache)", runCacheClear},
		{"check", "Run code style, vet, lint and tests; the work is done when this passes", runCheck},
		{"db:seed", "Fill the tables with the rows of the seeds of app.Seeds(...)", runSeed},
		{"down", "Stop and remove the Docker services of the project (docker compose down)", compose("down")},
		{"list", "List the commands", runList},
		{"logs", "Show the logs of the Docker services, such as orbel logs -f api (docker compose logs)", compose("logs")},
		{"make:api", "Create the domains and routes of an OpenAPI document: make:api openapi.json", runMakeAPI},
		{"make:migration", "Create the next migration of database/migrations: make:migration create_posts", runMakeMigration},
		{"make:resource", "Create a domain in internal/: make:resource Product name:string price:float", runMakeResource},
		{"mcp", "Start the development MCP server on stdio, for the AI agents that write the project", runMCP},
		{"migrate", "Apply the migrations of database/migrations not applied yet", runMigrate},
		{"migrate:status", "List the migrations, with when each was applied", runMigrateStatus},
		{"openapi", "Print the OpenAPI 3.1 document of the routes, or write it with --output=file", runOpenAPI},
		{"routes", "List the routes by version, with their rules and handler", runRoutes},
		{"serve", "Serve the API on http://127.0.0.1:8000 (HOST, PORT)", runServe},
		{"up", "Start the API and its services with Docker (docker compose up)", compose("up")},
		{"version:deprecate", "Deprecate an API version: version:deprecate 1 --sunset=2027-07-01", runVersionDeprecate},
		{"version:new", "Start the next API version: copy the last routes/vN.go to routes/vN+1.go", runVersionNew},
	}
}

// Run runs the command and returns its exit code.
func (c *cli) Run(ctx context.Context) int {
	name := c.argument(0, "list")

	for _, command := range commands() {
		if command.name == name {
			return command.run(ctx, c)
		}
	}

	fmt.Fprintf(c.out, "Unknown command %q. Run orbel list.\n", name)

	return 2
}

func runList(_ context.Context, c *cli) int {
	if c.json {
		var list []map[string]string

		for _, command := range commands() {
			list = append(list, map[string]string{"name": command.name, "description": command.description})
		}

		return c.print(map[string]any{"version": orbel.Version, "commands": list})
	}

	table := tabwriter.NewWriter(c.out, 0, 0, 2, ' ', 0)
	fmt.Fprintf(table, "Orbel %s\n\n", orbel.Version)

	for _, command := range commands() {
		fmt.Fprintf(table, "  %s\t%s\n", command.name, command.description)
	}

	_ = table.Flush()

	return 0
}

func runRoutes(_ context.Context, c *cli) int {
	var routes []map[string]any

	for _, route := range c.app.Routes() {
		description := route.Describe()
		routes = append(routes, map[string]any{
			"method": route.Method, "path": route.Path, "version": route.Version,
			"handler": description.Handler, "summary": description.Summary, "rules": description.Rules,
		})
	}

	if c.json {
		return c.print(map[string]any{"routes": routes})
	}

	table := tabwriter.NewWriter(c.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "METHOD\tPATH\tVERSION\tHANDLER\tSUMMARY")

	for _, route := range routes {
		fmt.Fprintf(table, "%s\t%s\t%d\t%s\t%s\n",
			route["method"], route["path"], route["version"], route["handler"], route["summary"])
	}

	_ = table.Flush()

	return 0
}

func runOpenAPI(_ context.Context, c *cli) int {
	// The document holds strings, booleans, maps, slices and finite numbers (rules refuse Inf and NaN): it encodes.
	document, _ := json.MarshalIndent(c.app.OpenAPI(), "", "    ")

	for _, arg := range c.args[1:] {
		if file, ok := strings.CutPrefix(arg, "--output="); ok {
			return c.write(file, append(document, '\n'))
		}
	}

	fmt.Fprintln(c.out, string(document))

	return 0
}

func (c *cli) write(file string, content []byte) int {
	if err := os.WriteFile(file, content, 0o600); err != nil {
		fmt.Fprintf(c.out, "Cannot write %q: %v\n", file, err)

		return 1
	}

	if c.json {
		return c.print(map[string]string{"written": file})
	}

	fmt.Fprintln(c.out, "Written: "+file)

	return 0
}

func runCacheClear(ctx context.Context, c *cli) int {
	if err := c.app.Cache.Clear(ctx); err != nil {
		fmt.Fprintln(c.out, err)

		return 1
	}

	if c.json {
		return c.print(map[string]bool{"cleared": true})
	}

	fmt.Fprintln(c.out, "Cache cleared.")

	return 0
}

func runServe(_ context.Context, c *cli) int {
	if err := c.app.Run(); err != nil {
		c.line("%v", err)

		return 1
	}

	return 0
}

func (c *cli) print(value any) int {
	encoder := json.NewEncoder(c.out)
	encoder.SetEscapeHTML(false)

	if err := encoder.Encode(value); err != nil {
		fmt.Fprintln(c.out, err)

		return 1
	}

	return 0
}

// argument is the argument at index i of the command line, or fallback when there is none.
func (c *cli) argument(i int, fallback string) string {
	if i < len(c.args) {
		return c.args[i]
	}

	return fallback
}

func (c *cli) line(format string, args ...any) {
	fmt.Fprintln(c.out, strings.TrimRight(fmt.Sprintf(format, args...), "\n"))
}
