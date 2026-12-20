package problem_test

import (
	"testing"

	"github.com/orbelhq/go-framework/problem"
)

func TestTheTitleIsTheReasonPhraseOfTheStatus(t *testing.T) {
	for status, want := range map[int]string{404: "Not Found", 422: "Unprocessable Content", 499: "Error"} {
		if got := problem.Title(status); got != want {
			t.Errorf("Title(%d) = %q, want %q", status, got, want)
		}
	}
}
