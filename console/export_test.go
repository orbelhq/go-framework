package console

import (
	"context"
	"io"

	orbel "github.com/orbelhq/go-framework"
)

// Runner runs a process, for the tests of the package.
type Runner = processRunner

// New returns a console that writes its results and its errors to out, for the tests of the package.
func New(app *orbel.App, args []string, out io.Writer, runner Runner) *cli {
	console := newCLI(args, runner)
	console.app, console.out, console.errs = app, out, out

	return console
}

// SetErrors sets where the console writes its errors, for the tests of the package.
func (c *cli) SetErrors(errs io.Writer) { c.errs = errs }

// SetInput sets what the console reads, for the tests of the package.
func (c *cli) SetInput(in io.Reader) { c.in = in }

// Run runs the command, for the tests of the package.
func (c *cli) Run(ctx context.Context) int { return c.run(ctx) }
