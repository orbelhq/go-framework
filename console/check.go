package console

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
)

// processRunner runs a process and returns its combined output and exit code. A canceled context stops the process.
type processRunner func(ctx context.Context, name string, args ...string) (output string, code int)

func execRunner(ctx context.Context, name string, args ...string) (string, int) {
	var output bytes.Buffer

	process := exec.CommandContext(ctx, name, args...)
	process.Stdout = &output
	process.Stderr = &output
	err := process.Run()

	var exit *exec.ExitError

	switch {
	case errors.As(err, &exit):
		return output.String(), exit.ExitCode()
	case err != nil:
		return err.Error(), 1
	}

	return output.String(), 0
}

// streamRunner runs a process with the input and output of the terminal.
func streamRunner(ctx context.Context, name string, args ...string) (string, int) {
	process := exec.CommandContext(ctx, name, args...)
	process.Stdin, process.Stdout, process.Stderr = os.Stdin, os.Stdout, os.Stderr

	if err := process.Run(); err != nil {
		if process.ProcessState != nil {
			return "", process.ProcessState.ExitCode()
		}

		return err.Error(), 1
	}

	return "", 0
}

var steps = []struct {
	name    string
	command []string
}{
	{"style", []string{"gofmt", "-l", "."}},
	{"vet", []string{"go", "vet", "./..."}},
	{"lint", []string{"golangci-lint", "run"}},
	{"tests", []string{"go", "test", "./..."}},
}

func runCheck(ctx context.Context, c *cli) int {
	var results []map[string]any

	passed := true

	for _, step := range steps {
		output, code := c.runner(ctx, step.command[0], step.command[1:]...)
		// gofmt -l lists the files to format and still exits with 0.
		ok := code == 0 && (step.name != "style" || strings.TrimSpace(output) == "")
		passed = passed && ok
		results = append(results, map[string]any{"name": step.name, "passed": ok, "exit_code": code, "output": output})

		if !c.json {
			c.report(step.name, ok, output)
		}
	}

	if c.json {
		c.print(map[string]any{"passed": passed, "steps": results})
	}

	if passed {
		return 0
	}

	return 1
}

func (c *cli) report(name string, ok bool, output string) {
	if ok {
		c.line("✓ %s", name)

		return
	}

	c.line("✗ %s", name)
	c.line("%s", output)
}
