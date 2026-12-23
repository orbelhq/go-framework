package console

import (
	"context"
	"io"

	orbel "github.com/orbelhq/go-framework/v2"
)

// Runner runs a process, for the tests of the package.
type Runner = processRunner

// New returns a console of the API, for the tests of the package.
func New(declare func(app *orbel.App), args []string) *cli {
	return newCLI(declare, args)
}

// WithOutputs sets where the console writes its results and its errors, for the tests of the package.
func (c *cli) WithOutputs(out, errs io.Writer) *cli {
	c.out, c.errs = out, errs

	return c
}

// WithRunner sets how the console runs its processes, for the tests of the package.
func (c *cli) WithRunner(runner Runner) *cli {
	c.runner, c.streams = runner, runner

	return c
}

// SetInput sets what the console reads, for the tests of the package.
func (c *cli) SetInput(in io.Reader) { c.in = in }

// Run runs the command, for the tests of the package.
func (c *cli) Run(ctx context.Context) int { return c.run(ctx) }
