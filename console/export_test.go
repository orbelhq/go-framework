package console

import (
	"context"
	"io"

	orbel "github.com/orbelhq/go-framework"
)

// Runner runs a process, for the tests of the package.
type Runner = processRunner

// New returns a console of the API that writes to the standard output, for the tests of the package.
func New(app *orbel.App, args []string) *cli {
	console := newCLI(args, nil)
	console.app = app

	return console
}

// WithOutput sets where the console writes its results and its errors, for the tests of the package.
func (c *cli) WithOutput(out io.Writer) *cli {
	c.out, c.errs = out, out

	return c
}

// WithRunner sets how the console runs its processes, for the tests of the package.
func (c *cli) WithRunner(runner Runner) *cli {
	c.runner, c.streams = runner, runner

	return c
}

// SetErrors sets where the console writes its errors, for the tests of the package.
func (c *cli) SetErrors(errs io.Writer) { c.errs = errs }

// SetInput sets what the console reads, for the tests of the package.
func (c *cli) SetInput(in io.Reader) { c.in = in }

// Run runs the command, for the tests of the package.
func (c *cli) Run(ctx context.Context) int { return c.run(ctx) }
