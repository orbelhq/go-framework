package console

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/orbelhq/go-framework/internal/strictlint"
)

// processRunner runs a process and returns its combined output and exit code. The context of the command stops it.
type processRunner func(process *exec.Cmd) (output string, code int)

func execRunner(process *exec.Cmd) (string, int) {
	var output bytes.Buffer

	process.Stdout = &output
	process.Stderr = &output

	return exitOf(process.Run(), output.String())
}

// exitOf is the output and the exit code of a process that ended with err; a process that could not start answers
// why, with 1.
func exitOf(err error, output string) (string, int) {
	if exit, failed := errors.AsType[*exec.ExitError](err); failed {
		return output, exit.ExitCode()
	}

	if err != nil {
		return err.Error(), 1
	}

	return output, 0
}

// streamRunner runs a process with the input and output of the terminal.
func streamRunner(process *exec.Cmd) (string, int) {
	process.Stdin, process.Stdout, process.Stderr = os.Stdin, os.Stdout, os.Stderr

	if err := process.Run(); err != nil && process.ProcessState == nil {
		return err.Error(), 1
	}

	return "", process.ProcessState.ExitCode()
}

// A step of orbel check: a process, or a check run in this process. gofmt -l lists the files to format and still
// exits with 0: its output fails it.
type step struct {
	name         string
	process      *exec.Cmd
	inProcess    func() (output string, code int)
	failOnOutput bool
}

// checkSteps are the steps of orbel check, stopped with the context.
func checkSteps(ctx context.Context) []step {
	return []step{
		{name: "style", process: exec.CommandContext(ctx, "gofmt", "-l", "."), failOnOutput: true},
		{name: "vet", process: exec.CommandContext(ctx, "go", "vet", "./...")},
		{name: "lint", process: exec.CommandContext(ctx, "golangci-lint", "run")},
		{name: "strict", inProcess: strictFindings},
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
	steps := checkSteps(ctx)

	var err error

	for i := 0; i < len(steps) && err == nil; i++ {
		err = c.runStep(&all, steps[i])
	}

	return all.outcome(err)
}

// runStep runs the step, adds it to all and shows it.
func (c *cli) runStep(all *checkedAll, step step) error {
	done := c.check(step)
	all.Passed = all.Passed && done.Passed
	all.Steps = append(all.Steps, done)

	return c.show(done)
}

// show writes the line of a step as it ends; with -json, the steps come in the result only.
func (c *cli) show(done checked) error {
	if c.json {
		return nil
	}

	_, err := io.WriteString(c.out, done.text())

	return err
}

// outcome is the result of orbel check: err when a line could not be written, exit code 1 when a step failed.
func (all checkedAll) outcome(err error) (result, error) {
	if err != nil {
		return nil, err
	}

	if !all.Passed {
		return all, exitCode(1)
	}

	return all, nil
}

// check runs the step.
func (c *cli) check(step step) checked {
	output, code := c.outcomeOf(step)
	passed := code == 0 && (!step.failOnOutput || strings.TrimSpace(output) == "")

	return checked{Name: step.name, Passed: passed, ExitCode: code, Output: output}
}

// outcomeOf runs the step: its process with the runner of the command, or its check in this process.
func (c *cli) outcomeOf(step step) (string, int) {
	if step.inProcess != nil {
		return step.inProcess()
	}

	return c.runner(step.process)
}

// strictFindings checks the project against the rules of AGENTS.md that golangci-lint does not have: blocks nested
// once at most, constructors of 2 parameters at most, no vague name. Each finding is a line; any fails the step.
func strictFindings() (string, int) {
	findings, err := strictlint.CheckDir(".")
	if err != nil {
		return err.Error(), 1
	}

	var report strings.Builder
	for _, finding := range findings {
		report.WriteString(finding.String() + "\n")
	}

	return report.String(), min(len(findings), 1)
}

// text is the line of a step, and its output when it failed.
func (c checked) text() string {
	if c.Passed {
		return lines("✓ " + c.Name)
	}

	return lines("✗ "+c.Name, strings.TrimRight(c.Output, "\n"))
}
