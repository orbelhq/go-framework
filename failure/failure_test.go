package failure_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/orbelhq/go-framework/failure"
)

// errDeactivated is the refusal of a rule, which the code that calls it wraps.
const errDeactivated = failure.Refused("The user is already deactivated.")

func TestARefusalIsFoundThroughAWrapWithItsMessage(t *testing.T) {
	wrapped := fmt.Errorf("deactivate user 7: %w", errDeactivated)

	if refused, ok := errors.AsType[failure.Refused](wrapped); !ok || refused != errDeactivated {
		t.Errorf("errors.AsType(%v) = %q, %v, want the refusal", wrapped, refused, ok)
	}
}

func TestAWrappedRefusalSaysItsMessage(t *testing.T) {
	if got := fmt.Errorf("deactivate user 7: %w", errDeactivated).Error(); got != "deactivate user 7: "+
		"The user is already deactivated." {
		t.Errorf("the wrapped refusal says %q", got)
	}
}

func TestANotFoundIsItsMessage(t *testing.T) {
	if got := failure.NotFound("No user has this email.").Error(); got != "No user has this email." {
		t.Errorf("NotFound.Error() = %q", got)
	}
}
