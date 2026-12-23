// Package console is the orbel command of a project: go run ./cmd/orbel routes, orbel make resource Product
// name:string. Every command prints its result on the standard output, as one JSON object with --json, wherever it
// stands, and its error on the standard error, or as {"error": "..."} with --json. It exits with 0 on success, 1 on
// failure and 2 on a usage error.
package console

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"syscall"

	orbel "github.com/orbelhq/go-framework/v2"
)

// command is one command: its name, such as "make resource", its description and its run. flags declares the
// flags of the command besides --json. needsApp builds the API before it runs; tool gives it to the AI agents of
// orbel mcp.
type command struct {
	name        string
	words       []string
	description string
	run         func(ctx context.Context, c *cli) (result, error)
	flags       func(flags *flag.FlagSet, c *cli)
	needsApp    bool
	tool        bool
}

// The modes of the files and folders that the commands write in the project, its sources: the umask of the
// developer decides, as for a file of an editor. A new migration has the same (database/new_migration.go).
const (
	sourceFile   fs.FileMode = 0o666
	sourceFolder fs.FileMode = 0o777
)

// project is the folder of the project, where the commands read and write its files: no path leaves it.
type project struct {
	root *os.Root
}

// cli runs the commands of one API. args are the arguments after the words of the command and its flags.
type cli struct {
	declare func(app *orbel.App)
	app     *orbel.App
	project project
	args    []string
	json    bool
	output  string
	sunset  string
	in      io.Reader
	out     io.Writer
	errs    io.Writer
	runner  processRunner
	// streams runs the processes that use the terminal, such as docker compose logs --follow.
	streams processRunner
}

// Run runs the command named by the first argument and returns the exit code:
// os.Exit(console.Run(bootstrap.API, os.Args[1:])). A command that needs the API builds it first with the
// configuration of .env; the others, such as list or check, run even when .env or the database is wrong. An
// interrupt or a SIGTERM cancels the command.
func Run(declare func(app *orbel.App), args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return newCLI(declare, args).run(ctx)
}

// newCLI returns a console of the API on the terminal.
func newCLI(declare func(app *orbel.App), args []string) *cli {
	return &cli{
		declare: declare, args: args, in: os.Stdin, out: os.Stdout, errs: os.Stderr,
		runner: execRunner, streams: streamRunner,
	}
}

// streamed is the output of a process that used the terminal, or why it could not start.
type streamed struct {
	Output string `json:"output"`
}

func (s streamed) text() string {
	return s.Output
}

func (c *cli) stream(process *exec.Cmd) (result, error) {
	output, code := c.streams(process)

	if code != 0 {
		return streamed{Output: output}, exitCode(code)
	}

	return streamed{Output: output}, nil
}

// run runs the command in the project of the working directory, writes its result and returns its exit code.
func (c *cli) run(ctx context.Context) int {
	root, err := os.OpenRoot(".")
	if err != nil {
		return c.render(nil, fmt.Errorf("cannot open the folder of the project: %w", err))
	}

	defer func() { _ = root.Close() }()

	c.project = project{root: root}
	code := c.dispatch(ctx, orList(c.words()))

	return max(code, c.close())
}

// close releases the database of the API, when the command opened it: it returns 1 when it cannot.
func (c *cli) close() int {
	if c.app == nil {
		return 0
	}

	return failureCode(c.app.Close())
}

// words are the command line without --json, which may stand anywhere.
func (c *cli) words() []string {
	isJSON := func(word string) bool { return word == "--json" }
	c.json = slices.ContainsFunc(c.args, isJSON)

	return slices.DeleteFunc(slices.Clone(c.args), isJSON)
}

// orList is the command line, or list when it is empty.
func orList(args []string) []string {
	if len(args) == 0 {
		return []string{"list"}
	}

	return args
}

// dispatch runs the command that the arguments name.
func (c *cli) dispatch(ctx context.Context, args []string) int {
	command, rest, found := find(args)
	if !found {
		return c.render(nil, usage("unknown command %q: run orbel list", args[0]))
	}

	return c.runCommand(ctx, command, rest)
}

// runCommand reads the flags of the command, then runs it with the arguments that follow them.
func (c *cli) runCommand(ctx context.Context, command command, args []string) int {
	if code, parsed := c.parseFlags(command, args); !parsed {
		return code
	}

	if err := c.loadApp(command); err != nil {
		return c.render(nil, err)
	}

	return c.render(command.run(ctx, c))
}

// parseFlags reads the flags, before, between and after the arguments, and keeps the arguments. The flag package
// writes the usage and the errors of the flags to the error output: -h exits with 0, a wrong flag with 2.
func (c *cli) parseFlags(command command, args []string) (int, bool) {
	flags := c.flagSet(command)
	err := flags.Parse(args)
	c.args = nil

	for err == nil && flags.NArg() > 0 {
		c.args = append(c.args, flags.Arg(0))
		err = flags.Parse(flags.Args()[1:])
	}

	if errors.Is(err, flag.ErrHelp) {
		return 0, false
	}

	return 2, err == nil
}

// flagSet declares --json and the flags of the command.
func (c *cli) flagSet(command command) *flag.FlagSet {
	flags := flag.NewFlagSet("orbel "+command.name, flag.ContinueOnError)
	flags.SetOutput(c.errs)
	flags.BoolVar(&c.json, "json", c.json, "print one JSON object")

	if command.flags != nil {
		command.flags(flags, c)
	}

	return flags
}

// loadApp builds the API for a command that needs it.
func (c *cli) loadApp(command command) error {
	if !command.needsApp || c.app != nil {
		return nil
	}

	cfg, err := orbel.LoadConfig(".env")
	if err != nil {
		return err
	}

	c.app, err = orbel.New(cfg, c.declare)

	return err
}

// find is the command whose words start the arguments, the longest one: migrate status before migrate.
func find(args []string) (command, []string, bool) {
	var best command

	for _, candidate := range commands() {
		best = longer(best, candidate, args)
	}

	return best, args[len(best.words):], best.words != nil
}

// longer is the candidate when it starts the arguments with more words than best, best otherwise.
func longer(best, candidate command, args []string) command {
	if candidate.beats(best, args) {
		return candidate
	}

	return best
}

// beats tells whether the command starts the arguments with more words than best.
func (c command) beats(best command, args []string) bool {
	return len(c.words) > len(best.words) && len(args) >= len(c.words) && slices.Equal(args[:len(c.words)], c.words)
}

// cleared is the result of orbel cache clear.
type cleared struct {
	Cleared bool `json:"cleared"`
}

func (cleared) text() string {
	return lines("Cache cleared.")
}

func runCacheClear(ctx context.Context, c *cli) (result, error) {
	if err := c.app.Cache().Clear(ctx); err != nil {
		return nil, err
	}

	return cleared{Cleared: true}, nil
}

// pruned is the result of orbel cache prune.
type pruned struct {
	Pruned bool `json:"pruned"`
}

func (pruned) text() string {
	return lines("Expired entries deleted.")
}

func runCachePrune(ctx context.Context, c *cli) (result, error) {
	if err := c.app.Prune(ctx); err != nil {
		return nil, err
	}

	return pruned{Pruned: true}, nil
}

func runServe(ctx context.Context, c *cli) (result, error) {
	return nil, c.app.Run(ctx)
}

// argument is the argument at index i of the command line, or fallback when there is none.
func (c *cli) argument(i int, fallback string) string {
	if i < len(c.args) {
		return c.args[i]
	}

	return fallback
}
