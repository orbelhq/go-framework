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
	"os/signal"
	"slices"
	"strings"
	"text/tabwriter"

	orbel "github.com/orbelhq/go-framework"
)

// command is one command: its words, such as "make resource", its description and its run. flags declares the
// flags of the command besides -json; a command that hands its arguments to another program reads them raw.
type command struct {
	name        string
	description string
	run         func(ctx context.Context, c *cli) int
	flags       func(flags *flag.FlagSet, c *cli)
	raw         bool
}

// cli runs the commands of one API. args are the arguments after the words of the command and its flags.
type cli struct {
	app    *orbel.App
	args   []string
	json   bool
	output string
	until  string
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
	return &cli{app: app, args: args, in: os.Stdin, out: out, runner: runner, streams: runner}
}

func (c *cli) stream(ctx context.Context, name string, args ...string) int {
	output, code := c.streams(ctx, name, args...)
	fmt.Fprintf(c.out, "%s", output)

	return code
}

// Run runs the command and returns its exit code.
func (c *cli) Run(ctx context.Context) int {
	if len(c.args) == 0 {
		c.args = []string{"list"}
	}

	command, rest, found := find(c.args)

	if !found {
		fmt.Fprintf(c.out, "Unknown command %q. Run orbel list.\n", c.args[0])

		return 2
	}

	if command.raw {
		c.args = rest

		return command.run(ctx, c)
	}

	return c.parse(ctx, command, rest)
}

// parse reads the flags of the command, then runs it with the arguments that follow them.
func (c *cli) parse(ctx context.Context, command command, args []string) int {
	flags := flag.NewFlagSet("orbel "+command.name, flag.ContinueOnError)
	flags.SetOutput(c.out)
	flags.BoolVar(&c.json, "json", false, "print one JSON object")

	if command.flags != nil {
		command.flags(flags, c)
	}

	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}

	c.args = flags.Args()

	return command.run(ctx, c)
}

// find is the command whose words start the arguments, the longest one: migrate status before migrate.
func find(args []string) (command, []string, bool) {
	var best command

	for _, candidate := range commands() {
		words := strings.Fields(candidate.name)

		if len(words) > len(strings.Fields(best.name)) && len(args) >= len(words) &&
			slices.Equal(args[:len(words)], words) {
			best = candidate
		}
	}

	return best, args[len(strings.Fields(best.name)):], best.name != ""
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

	if c.output != "" {
		return c.write(c.output, append(document, '\n'))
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
