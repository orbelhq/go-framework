package console

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// show adds text to what the command shows; flush writes it to the terminal.
func (c *cli) show(text string) {
	c.shown.WriteString(text)
}

// flush writes what the command has shown so far to the terminal.
func (c *cli) flush() error {
	text := c.shown.String()
	c.shown.Reset()
	_, err := io.WriteString(c.out, text)

	return err
}

// line shows one line of text.
func (c *cli) line(format string, args ...any) {
	c.show(strings.TrimRight(fmt.Sprintf(format, args...), "\n") + "\n")
}

// print writes the value to the terminal as one JSON object, after what the command has shown.
func (c *cli) print(value any) int {
	encoder := json.NewEncoder(&c.shown)
	encoder.SetEscapeHTML(false)

	if err := encoder.Encode(value); err != nil {
		c.line("%v", err)

		return 1
	}

	if err := c.flush(); err != nil {
		return 1
	}

	return 0
}

// table shows the rows in columns two spaces apart; the last column is not padded. Every row has a cell. The
// columns are measured in runes; text/tabwriter would add write errors that a strings.Builder never returns.
func (c *cli) table(rows [][]string) {
	var widths []int

	for _, row := range rows {
		for i, cell := range row[:len(row)-1] {
			if i == len(widths) {
				widths = append(widths, 0)
			}

			widths[i] = max(widths[i], utf8.RuneCountInString(cell))
		}
	}

	var text strings.Builder

	for _, row := range rows {
		for i, cell := range row[:len(row)-1] {
			text.WriteString(cell + strings.Repeat(" ", widths[i]-utf8.RuneCountInString(cell)+2))
		}

		text.WriteString(row[len(row)-1] + "\n")
	}

	c.show(text.String())
}
