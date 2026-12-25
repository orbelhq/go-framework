package orbel

import (
	"errors"
	"log/slog"
	"net/http"
	"regexp"
)

// logInternal logs the error behind a 500 or more, which the client never reads outside debug, with the stack of a
// panic.
func (a *App) logInternal(r *http.Request, err error) {
	attrs := []slog.Attr{
		slog.Any("error", loggable(err)), slog.String("method", r.Method), slog.String("path", r.URL.Path),
	}

	if panicked, ok := errors.AsType[*panicError](err); ok {
		attrs = append(attrs, slog.String("stack", string(panicked.stack)))
	}

	a.config.Logger.LogAttrs(r.Context(), slog.LevelError, "internal error", attrs...)
}

// hiddenValue replaces a value in the log.
const hiddenValue = "[hidden]"

// quotedValue is a rule that hides the value of an error of a database, and keeps what stands around it.
type quotedValue struct {
	pattern *regexp.Regexp
	shown   string
}

// Each pattern reads to the last quote that can end the value, as a value may hold quotes and line breaks too.
var (
	// mysqlError is the start of an error of MySQL.
	mysqlError = regexp.MustCompile(`Error \d+ \(`)
	// mysqlValues are the errors 1292 and 1525, whose value ends the text, then 1062, then 1366 and 1411.
	mysqlValues = []quotedValue{
		{regexp.MustCompile(`(?s)((?:Truncated incorrect|1525 \(\w+\): Incorrect) \w+ value: )'.*`), "${1}" + hiddenValue},
		{regexp.MustCompile(`(?s)(Duplicate entry )'.*'( for key )`), "${1}" + hiddenValue + "${2}"},
		{regexp.MustCompile(`(?s)(Incorrect \w+ value: )'.*'( for (?:column|function) )`), "${1}" + hiddenValue + "${2}"},
	}
	// postgresData is an error of PostgreSQL that quotes a value: one of the class 22, data exception, or a text search
	// that is not written well. The others name a table, a column or a constraint, which the log keeps.
	postgresData   = regexp.MustCompile(`SQLSTATE 22\w{3}|in tsquery: "`)
	postgresValues = []quotedValue{
		{regexp.MustCompile(`(?s)(ERROR: [^"]*)".*"([^"]*\(SQLSTATE )`), `${1}"` + hiddenValue + `"${2}`},
	}
)

// maskedError is an error whose text hides the values that the database quotes. It wraps the error, so that a handler
// of the log still finds its type.
type maskedError struct {
	error
	text string
}

func (e *maskedError) Error() string { return e.text }
func (e *maskedError) Unwrap() error { return e.error }

// loggable is the error without the values that a database quotes in its own, such as the email that another row has:
// they are data of the clients, which the log must not hold.
func loggable(err error) error {
	text := err.Error()
	masked := text

	for _, quoted := range quotedValues(text) {
		masked = quoted.pattern.ReplaceAllString(masked, quoted.shown)
	}

	if masked == text {
		return err
	}

	return &maskedError{error: err, text: masked}
}

// quotedValues are the rules of the database that gave the error, none when it quotes no value.
func quotedValues(text string) []quotedValue {
	switch {
	case postgresData.MatchString(text):
		return postgresValues
	case mysqlError.MatchString(text):
		return mysqlValues
	default:
		return nil
	}
}
