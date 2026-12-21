package console

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
)

// processRunner runs a process and returns its combined output and exit code. The context of the command stops it.
type processRunner func(process *exec.Cmd) (output string, code int)

func execRunner(process *exec.Cmd) (string, int) {
	var output bytes.Buffer

	process.Stdout = &output
	process.Stderr = &output
	err := process.Run()

	exit, failed := errors.AsType[*exec.ExitError](err)

	switch {
	case failed:
		return output.String(), exit.ExitCode()
	case err != nil:
		return err.Error(), 1
	}

	return output.String(), 0
}

// streamRunner runs a process with the input and output of the terminal.
func streamRunner(process *exec.Cmd) (string, int) {
	process.Stdin, process.Stdout, process.Stderr = os.Stdin, os.Stdout, os.Stderr

	if err := process.Run(); err != nil {
		if process.ProcessState != nil {
			return "", process.ProcessState.ExitCode()
		}

		return err.Error(), 1
	}

	return "", 0
}

// A step of orbel check. gofmt -l lists the files to format and still exits with 0: its output fails it.
type step struct {
	name         string
	process      *exec.Cmd
	failOnOutput bool
}

// checkSteps are the steps of orbel check, stopped with the context.
func checkSteps(ctx context.Context) []step {
	return []step{
		{name: "style", process: exec.CommandContext(ctx, "gofmt", "-l", "."), failOnOutput: true},
		{name: "vet", process: exec.CommandContext(ctx, "go", "vet", "./...")},
		{name: "lint", process: exec.CommandContext(ctx, "golangci-lint", "run")},
		{name: "tests", process: exec.CommandContext(ctx, "go", "test", "-race", "./...")},
	}
}

// checked is the result of a step, as orbel check -json prints it.
type checked struct {
	Name     string `json:"name"`
	Passed   bool   `json:"passed"`
	ExitCode int    `json:"exit_code"`
	Output   string `json:"output"`
}

func runCheck(ctx context.Context, c *cli) int {
	var results []checked

	passed := true

	for _, step := range checkSteps(ctx) {
		result := c.check(step)
		passed = passed && result.Passed
		results = append(results, result)

		if c.json {
			continue
		}

		c.report(result)

		if err := c.flush(); err != nil {
			return 1
		}
	}

	if c.json && c.print(map[string]any{"passed": passed, "steps": results}) != 0 {
		return 1
	}

	if passed {
		return 0
	}

	return 1
}

// check runs the process of the step.
func (c *cli) check(step step) checked {
	output, code := c.runner(step.process)
	passed := code == 0 && (!step.failOnOutput || strings.TrimSpace(output) == "")

	return checked{Name: step.name, Passed: passed, ExitCode: code, Output: output}
}

// report shows the result of a step: its output when it failed.
func (c *cli) report(result checked) {
	if result.Passed {
		c.line("✓ %s", result.Name)

		return
	}

	c.line("✗ %s", result.Name)
	c.line("%s", result.Output)
}
