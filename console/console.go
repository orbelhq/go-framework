// Package console is the orbel command of a project: go run ./cmd/orbel routes, orbel make resource Product
// name:string. Flags come before the arguments, as the flag package reads them: orbel make resource -json Product.
// Every command prints JSON with -json, and exits with 0 on success, 1 on failure and 2 on a usage error.
package console

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"syscall"

	orbel "github.com/orbelhq/go-framework"
)

// command is one command: its words, such as "make resource", its description and its run. flags declares the
// flags of the command besides -json.
type command struct {
	name        string
	description string
	run         func(ctx context.Context, c *cli) int
	flags       func(flags *flag.FlagSet, c *cli)
}

// project is the folder of the project, where the commands read and write its files: no path leaves it.
type project struct {
	root *os.Root
}

// cli runs the commands of one API. args are the arguments after the words of the command and its flags.
type cli struct {
	app     *orbel.App
	project project
	args    []string
	json    bool
	output  string
	sunset  string
	in      io.Reader
	out     io.Writer
	// shown holds the text that the command shows until it is flushed to out.
	shown  strings.Builder
	runner processRunner
	// streams runs the processes that use the terminal, such as docker compose logs --follow.
	streams processRunner
}

// Run builds the API with the configuration of .env, runs the command named by the first argument and returns the
// exit code: os.Exit(console.Run(routes.API, os.Args[1:])). An interrupt or a SIGTERM cancels the command.
func Run(build func(orbel.Config) (*orbel.App, error), args []string) int {
	app, err := loadAPI(build)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	console := newCLI(app, args, os.Stdout, execRunner)
	console.streams = streamRunner

	return console.Run(ctx)
}

// loadAPI builds the API with the configuration of .env.
func loadAPI(build func(orbel.Config) (*orbel.App, error)) (*orbel.App, error) {
	cfg, err := orbel.LoadConfig(".env")
	if err != nil {
		return nil, err
	}

	return build(cfg)
}

// newCLI returns a console that writes to out and runs processes with runner.
func newCLI(app *orbel.App, args []string, out io.Writer, runner processRunner) *cli {
	return &cli{app: app, args: args, in: os.Stdin, out: out, runner: runner, streams: runner}
}

func (c *cli) stream(process *exec.Cmd) int {
	output, code := c.streams(process)
	c.show(output)

	return code
}

// Run runs the command in the project of the working directory, shows its output and returns its exit code.
func (c *cli) Run(ctx context.Context) int {
	code := c.dispatch(ctx)

	if err := c.flush(); err != nil {
		return 1
	}

	return code
}

// dispatch runs the command named by the arguments in the project of the working directory.
func (c *cli) dispatch(ctx context.Context) int {
	root, err := os.OpenRoot(".")
	if err != nil {
		c.line("Cannot open the folder of the project: %v", err)

		return 1
	}

	defer func() { _ = root.Close() }()

	c.project = project{root: root}

	if len(c.args) == 0 {
		c.args = []string{"list"}
	}

	command, rest, found := find(c.args)

	if !found {
		c.line("Unknown command %q. Run orbel list.", c.args[0])

		return 2
	}

	return c.runCommand(ctx, command, rest)
}

// runCommand reads the flags of the command, then runs it with the arguments that follow them.
func (c *cli) runCommand(ctx context.Context, command command, args []string) int {
	flags := flag.NewFlagSet("orbel "+command.name, flag.ContinueOnError)
	flags.SetOutput(c.out)
	flags.BoolVar(&c.json, "json", false, "print one JSON object")

	if command.flags != nil {
		command.flags(flags, c)
	}

	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}

	if err != nil {
		return 2
	}

	c.args = flags.Args()

	return command.run(ctx, c)
}

// find is the command whose words start the arguments, the longest one: migrate status before migrate.
func find(args []string) (command, []string, bool) {
	var best command

	bestWords := 0

	for _, candidate := range commands() {
		words := strings.Fields(candidate.name)

		if len(words) > bestWords && len(args) >= len(words) && slices.Equal(args[:len(words)], words) {
			best, bestWords = candidate, len(words)
		}
	}

	return best, args[bestWords:], bestWords > 0
}

func runList(_ context.Context, c *cli) int {
	sorted := slices.SortedFunc(slices.Values(commands()), func(a, b command) int {
		return strings.Compare(a.name, b.name)
	})

	if c.json {
		var list []map[string]string

		for _, command := range sorted {
			list = append(list, map[string]string{"name": command.name, "description": command.description})
		}

		return c.print(map[string]any{"version": orbel.Version, "commands": list})
	}

	c.line("Orbel %s", orbel.Version)
	c.line("")

	rows := make([][]string, len(sorted))

	for i, command := range sorted {
		rows[i] = []string{"  " + command.name, command.description}
	}

	c.table(rows)

	return 0
}

func runRoutes(_ context.Context, c *cli) int {
	var routes []map[string]any

	for route := range c.app.Routes() {
		description := route.Describe()
		routes = append(routes, map[string]any{
			"method": route.Method, "path": route.Path, "version": route.Version,
			"handler": description.Handler, "summary": description.Summary, "rules": description.Rules,
		})
	}

	if c.json {
		return c.print(map[string]any{"routes": routes})
	}

	rows := [][]string{{"METHOD", "PATH", "VERSION", "HANDLER", "SUMMARY"}}

	for _, route := range routes {
		rows = append(rows, []string{
			fmt.Sprint(route["method"]), fmt.Sprint(route["path"]), fmt.Sprint(route["version"]),
			fmt.Sprint(route["handler"]), fmt.Sprint(route["summary"]),
		})
	}

	c.table(rows)

	return 0
}

func runOpenAPI(_ context.Context, c *cli) int {
	// The document holds strings, booleans, maps, slices and finite numbers (rules refuse Inf and NaN): it encodes.
	document, _ := json.MarshalIndent(c.app.OpenAPI(), "", "    ")

	if c.output != "" {
		return c.writeOutput(c.output, append(document, '\n'))
	}

	c.line("%s", document)

	return 0
}

func (c *cli) writeOutput(file string, content []byte) int {
	if err := c.project.root.WriteFile(file, content, 0o600); err != nil {
		c.line("Cannot write %q: %v", file, err)

		return 1
	}

	if c.json {
		return c.print(map[string]string{"written": file})
	}

	c.line("Written: %s", file)

	return 0
}

func runCacheClear(ctx context.Context, c *cli) int {
	if err := c.app.Cache().Clear(ctx); err != nil {
		c.line("%v", err)

		return 1
	}

	if c.json {
		return c.print(map[string]bool{"cleared": true})
	}

	c.line("Cache cleared.")

	return 0
}

func runServe(ctx context.Context, c *cli) int {
	if err := c.app.Run(ctx); err != nil {
		c.line("%v", err)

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
