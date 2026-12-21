package console

import (
	"strings"
	"testing"
)

func TestPrintReportsAValueThatIsNotJSON(t *testing.T) {
	var out strings.Builder

	console := newCLI(nil, nil, &out, nil)

	if code := console.print(make(chan int)); code != 1 {
		t.Errorf("print(chan) = %d, want 1", code)
	}

	if err := console.flush(); err != nil || !strings.Contains(out.String(), "unsupported type") {
		t.Errorf("print(chan) showed %q, %v", out.String(), err)
	}
}
