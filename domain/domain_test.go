package domain_test

import (
	"errors"
	"testing"

	"github.com/orbelhq/go-framework/v2/domain"
)

func TestARefusalSaysItsMessage(t *testing.T) {
	cause := errors.New("UNIQUE constraint failed")
	messages := map[string]error{
		"The user is already inactive.":     domain.Refused("The user is already inactive."),
		"No price for this day.":            domain.NotFound("No price for this day."),
		"The email field is already taken.": domain.Taken("email"),
	}

	for want, err := range messages {
		if err.Error() != want {
			t.Errorf("message = %q, want %q", err, want)
		}
	}

	if err := (&domain.RefusedError{Message: "Refused.", Cause: cause}); !errors.Is(err, cause) {
		t.Errorf("%v does not hold its cause", err)
	}
}
