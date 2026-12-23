package console

import "testing"

func TestAnExitCodeTellsItsStatus(t *testing.T) {
	if got := exitCode(3).Error(); got != "exit status 3" {
		t.Errorf("Error = %q", got)
	}
}
