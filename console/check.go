package console

import (
	"bytes"
	"context"
	"errors"
	"io"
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

// checkedAll is the result of orbel check. Without -json, each step is shown as it ends.
type checkedAll struct {
	Passed bool      `json:"passed"`
	Steps  []checked `json:"steps"`
}

func (checkedAll) text() string {
	return ""
}

func runCheck(ctx context.Context, c *cli) (result, error) {
	all := checkedAll{Passed: true}

	for _, step := range checkSteps(ctx) {
		result := c.check(step)
		all.Passed = all.Passed && result.Passed
		all.Steps = append(all.Steps, result)

		if c.json {
			continue
		}

		if _, err := io.WriteString(c.out, result.text()); err != nil {
			return nil, err
		}
	}

	if !all.Passed {
		return all, exitCode(1)
	}

	return all, nil
}

// check runs the process of the step.
func (c *cli) check(step step) checked {
	output, code := c.runner(step.process)
	passed := code == 0 && (!step.failOnOutput || strings.TrimSpace(output) == "")

	return checked{Name: step.name, Passed: passed, ExitCode: code, Output: output}
}

// text is the line of a step, and its output when it failed.
func (c checked) text() string {
	if c.Passed {
		return lines("✓ " + c.Name)
	}

	return lines("✗ "+c.Name, strings.TrimRight(c.Output, "\n"))
}
