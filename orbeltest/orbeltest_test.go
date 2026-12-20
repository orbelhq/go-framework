package orbeltest_test

import (
	"errors"
	"fmt"
	"math"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

// recorder is a test that records why it failed instead of stopping, to check the failures of the client.
type recorder struct {
	testing.TB
	failures []string
}

func (r *recorder) Fatalf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

func (r *recorder) failed(t *testing.T, want string) {
	t.Helper()

	if len(r.failures) != 1 || r.failures[0] != want {
		t.Errorf("failures = %q, want %q", r.failures, want)
	}

	r.failures = nil
}

func TestTheClientFailsTheTestOnWhatItCannotDo(t *testing.T) {
	test := &recorder{TB: t}

	orbeltest.New(test, func() (*orbel.App, error) { return nil, errors.New("no routes") })
	test.failed(t, "cannot build the API: no routes")

	client := orbeltest.New(test, orbel.New)
	client.Post("/v1/ratios", orbel.JSON{"ratio": math.Inf(1)})
	test.failed(t, "cannot encode the body: json: unsupported value: +Inf")

	var number int

	client.Get("/missing").Decode(&number)

	if len(test.failures) != 1 {
		t.Errorf("Decode of a problem into an int did not fail the test")
	}
}
