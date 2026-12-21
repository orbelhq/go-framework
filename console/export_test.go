package console

import (
	"io"

	orbel "github.com/orbelhq/go-framework"
)

// Runner runs a process, for the tests of the package.
type Runner = processRunner

// New returns a console, for the tests of the package.
func New(app *orbel.App, args []string, out io.Writer, runner Runner) *cli {
	return newCLI(app, args, out, runner)
}

// SetInput sets what the console reads, for the tests of the package.
func (c *cli) SetInput(in io.Reader) { c.in = in }
