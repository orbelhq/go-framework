package console_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
)

// expect runs the command on the API of the tests and fails the test unless it exits with code and its output holds
// each text. A text that starts with ^ starts the output.
func expect(t *testing.T, args []string, runner func(*exec.Cmd) (string, int), code int, texts ...string) {
	t.Helper()

	out, got := run(t, args, runner)
	verify(t, outcome{args, out, got}, code, texts)
}

// expectOn is expect on the API.
func expectOn(t *testing.T, api *orbel.App, args []string, code int, texts ...string) {
	t.Helper()

	out, got := runOn(t, api, args, nil)
	verify(t, outcome{args, out, got}, code, texts)
}

// outcome is what a command printed and the code it exited with.
type outcome struct {
	args []string
	out  string
	code int
}

// verify fails the test unless the command exited with code and its output holds each text.
func verify(t *testing.T, got outcome, code int, texts []string) {
	t.Helper()

	missing := slices.DeleteFunc(slices.Clone(texts), func(text string) bool { return holds(got.out, text) })
	if got.code != code || len(missing) > 0 {
		t.Errorf("%q = %d %s, want %d and %q", got.args, got.code, got.out, code, missing)
	}
}

// holds tells whether the output holds the text: it starts with it when the text starts with ^, it ends with it when
// the text ends with $, and it is the text with both.
func holds(out, text string) bool {
	body, starts := strings.CutPrefix(text, "^")
	body, ends := strings.CutSuffix(body, "$")

	return matchers[[2]bool{starts, ends}](out, body)
}

// matchers tell whether a text holds another, by where it must stand: anywhere, at the start, at the end, or alone.
var matchers = map[[2]bool]func(text, part string) bool{
	{false, false}: strings.Contains,
	{true, false}:  strings.HasPrefix,
	{false, true}:  strings.HasSuffix,
	{true, true}:   func(text, part string) bool { return text == part },
}

// expectOutput runs the command and fails the test unless it exits with code and writes exactly the output.
func expectOutput(t *testing.T, args []string, code int, output string) {
	t.Helper()

	expectOutputOn(t, built(t, app), args, code, output)
}

// expectOutputOn is expectOutput on the API.
func expectOutputOn(t *testing.T, api *orbel.App, args []string, code int, output string) {
	t.Helper()

	if out, got := runOn(t, api, args, nil); got != code || out != output {
		t.Errorf("%q = %d %q, want %d %q", args, got, out, code, output)
	}
}

// expectError runs the command and fails the test unless it exits with code, writes nothing to the output and the
// message to the error output.
func expectError(t *testing.T, args []string, code int, message string) {
	t.Helper()

	stdout, stderr, got := streams(t, args)

	if result := []any{got, stdout, holds(stderr, message)}; !reflect.DeepEqual(result, []any{code, "", true}) {
		t.Errorf("%q = %d, out %q, errors %q, want %d and %q", args, got, stdout, stderr, code, message)
	}
}

// expectJSONError runs the command with -json and fails the test unless it exits with code and prints
// {"error": "..."} on the output alone.
func expectJSONError(t *testing.T, args string, code int) {
	t.Helper()

	stdout, stderr, got := streams(t, strings.Fields(args))

	var printed struct {
		Error string `json:"error"`
	}

	err := json.Unmarshal([]byte(stdout), &printed)
	if result := []any{got, err, printed.Error != "", stderr}; !reflect.DeepEqual(result, []any{code, nil, true, ""}) {
		t.Errorf("%s = %d, out %q, errors %q, want %d and {\"error\": ...}", args, got, stdout, stderr, code)
	}
}

// decode reads the JSON output; an error fails the test.
func decode(t *testing.T, out string, into any) {
	t.Helper()

	if err := json.Unmarshal([]byte(out), into); err != nil {
		t.Fatalf("output = %s: %v", out, err)
	}
}

// passing runs no process and passes.
func passing(*exec.Cmd) (string, int) {
	return "", 0
}

// silenceStdout sends the standard output to /dev/null until the end of the test.
func silenceStdout(t *testing.T) {
	t.Helper()

	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(restoreStdout(os.Stdout, null))
	os.Stdout = null
}

// restoreStdout sets the standard output back and closes the file that stood in for it.
func restoreStdout(stdout, null *os.File) func() {
	return func() {
		os.Stdout = stdout
		_ = null.Close()
	}
}

// remove removes a file of the project.
func remove(t *testing.T, name string) {
	t.Helper()

	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
}

// folder makes a folder of the project.
func folder(t *testing.T, name string, mode os.FileMode) {
	t.Helper()

	if err := os.Mkdir(name, mode); err != nil {
		t.Fatal(err)
	}
}

// link makes a symbolic link of the project to the target, which need not exist.
func link(t *testing.T, target, name string) {
	t.Helper()

	if err := os.Symlink(target, name); err != nil {
		t.Fatal(err)
	}
}
