package orbel

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestTheLogHidesTheValuesThatADatabaseQuotes(t *testing.T) {
	for text, want := range map[string]string{
		"create: Error 1062 (23000): Duplicate entry 'ada@x.org' for key 'users.email'": "create: Error 1062 (23000): " +
			"Duplicate entry [hidden] for key 'users.email'",
		"Error 1062 (23000): Duplicate entry 'a' for key 'b\nada' for key 'users.email'": "Error 1062 (23000): " +
			"Duplicate entry [hidden] for key 'users.email'",
		"panic: Error 1366 (HY000): Incorrect integer value: 'ada' for column 'age' at row 1": "panic: Error 1366 (HY000): " +
			"Incorrect integer value: [hidden] for column 'age' at row 1",
		"Error 1292 (22007): Truncated incorrect DOUBLE value: 'x' for column 'ada'": "Error 1292 (22007): " +
			"Truncated incorrect DOUBLE value: [hidden]",
		"create user (Error 1525 (HY000): Incorrect DATE value: 'ada')": "create user (Error 1525 (HY000): " +
			"Incorrect DATE value: [hidden]",
		`list "orders": ERROR: invalid input syntax for type integer: "ada "x"" (SQLSTATE 22P02)`: `list "orders": ERROR: ` +
			`invalid input syntax for type integer: "[hidden]" (SQLSTATE 22P02)`,
		`ERROR: no operand in tsquery: "ada &" (SQLSTATE 42601)`: `ERROR: no operand in tsquery: "[hidden]" (SQLSTATE 42601)`,
	} {
		if got := loggable(errors.New(text)).Error(); got != want {
			t.Errorf("loggable(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestTheLogKeepsAnErrorThatQuotesNoValue(t *testing.T) {
	for _, text := range []string{
		"the disk is full", "Duplicate entry 'ada' for key 'x'", "Error 1054 (42S22): Unknown column 'agge'",
		`ERROR: duplicate key value violates unique constraint "users_email_key" (SQLSTATE 23505)`,
	} {
		if err := errors.New(text); !errors.Is(loggable(err), err) || loggable(err).Error() != text {
			t.Errorf("loggable(%q) = %q, want it unchanged", text, loggable(err))
		}
	}
}

func TestAHandlerOfTheLogFindsTheTypeOfAHiddenError(t *testing.T) {
	err := loggable(fmt.Errorf("Error 1062 (23000): Duplicate entry 'ada' for key 'x': %w", http.ErrAbortHandler))

	if !errors.Is(err, http.ErrAbortHandler) || strings.Contains(err.Error(), "ada") {
		t.Errorf("loggable = %q, want its cause and not its value", err)
	}
}
