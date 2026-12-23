package console

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// result is what a command gives back: one JSON object with --json, through the json tags of its fields, and its
// text otherwise.
type result interface {
	text() string
}

// usageError is a command line that the command cannot run, such as a missing argument: the exit code is 2.
type usageError struct {
	message string
}

func (e usageError) Error() string {
	return e.message
}

// usage is the usage error of the message.
func usage(format string, args ...any) error {
	return usageError{message: fmt.Sprintf(format, args...)}
}

// exitCode fails a command whose result already shows why, such as a step of orbel check or docker compose that
// failed: the console exits with the code and adds no message.
type exitCode int

func (e exitCode) Error() string {
	return "exit status " + strconv.Itoa(int(e))
}

// codeOf is the exit code of the error of a command: 0 without one, 2 for a usage error, 1 otherwise.
func codeOf(err error) int {
	if code, ok := errors.AsType[exitCode](err); ok {
		return int(code)
	}

	if _, ok := errors.AsType[usageError](err); ok {
		return 2
	}

	return failureCode(err)
}

// failureCode is 1 for an error, 0 without one.
func failureCode(err error) int {
	if err != nil {
		return 1
	}

	return 0
}

// render writes the result of a command to its output and its error to the error output, or both as one JSON
// object with --json, {"error": "..."} on failure. It returns the exit code: 1 when the output cannot be written.
func (c *cli) render(output result, err error) int {
	write := c.writeText

	if c.json {
		write = c.writeJSON
	}

	if failed := write(output, err); failed != nil {
		return 1
	}

	return codeOf(err)
}

// shown is the message of an error that the console shows: none for an exitCode, whose result tells why.
func shown(err error) (string, bool) {
	if _, ok := errors.AsType[exitCode](err); ok || err == nil {
		return "", false
	}

	return err.Error(), true
}

func (c *cli) writeText(output result, err error) error {
	return errors.Join(c.writeResult(output), c.writeMessage(err))
}

// writeResult writes the text of the result, when there is one.
func (c *cli) writeResult(output result) error {
	if output == nil {
		return nil
	}

	_, err := io.WriteString(c.out, output.text())

	return err
}

// writeMessage writes the message of the error, when the console shows one.
func (c *cli) writeMessage(err error) error {
	message, ok := shown(err)
	if !ok {
		return nil
	}

	_, failed := fmt.Fprintln(c.errs, message)

	return failed
}

func (c *cli) writeJSON(output result, err error) error {
	if message, failed := shown(err); failed {
		return c.encode(withError(output, message))
	}

	if output == nil {
		return nil
	}

	return c.encode(output)
}

// withError is the fields of the result, when there is one, and the message of the error under "error".
func withError(output result, message string) map[string]any {
	fields := map[string]any{}

	if output != nil {
		// A result is a struct of JSON values: it encodes, as an object.
		content, _ := json.Marshal(output)
		_ = json.Unmarshal(content, &fields)
	}

	fields["error"] = message

	return fields
}

// encode writes the value to the output as one line of JSON.
func (c *cli) encode(value any) error {
	encoder := json.NewEncoder(c.out)
	encoder.SetEscapeHTML(false)

	return encoder.Encode(value)
}

// lines is the text of the lines, each ended by a newline.
func lines(text ...string) string {
	return strings.Join(text, "\n") + "\n"
}

// table is the rows in columns two spaces apart; the last column is not padded. Every row has a cell. The columns
// are measured in runes.
func table(rows [][]string) string {
	widths := columnWidths(rows)

	var text strings.Builder

	for _, row := range rows {
		text.WriteString(tableRow(row, widths))
	}

	return text.String()
}

// columnWidths are the widths of the columns but the last one.
func columnWidths(rows [][]string) []int {
	var widths []int

	for _, row := range rows {
		widths = widen(widths, row[:len(row)-1])
	}

	return widths
}

// widen grows the widths to hold the cells.
func widen(widths []int, cells []string) []int {
	widths = append(widths, make([]int, max(0, len(cells)-len(widths)))...)

	for i, cell := range cells {
		widths[i] = max(widths[i], utf8.RuneCountInString(cell))
	}

	return widths
}

// tableRow is the line of the row, its cells padded to the widths.
func tableRow(row []string, widths []int) string {
	var text strings.Builder

	for i, cell := range row[:len(row)-1] {
		text.WriteString(cell + strings.Repeat(" ", widths[i]-utf8.RuneCountInString(cell)+2))
	}

	return text.String() + row[len(row)-1] + "\n"
}
