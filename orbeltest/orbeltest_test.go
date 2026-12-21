package orbeltest_test

import (
	"errors"
	"fmt"
	"math"
	"net/http"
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

	orbeltest.New(test, func(orbel.Config) (*orbel.App, error) { return nil, errors.New("no routes") })
	test.failed(t, "cannot build the API: no routes")

	client := orbeltest.New(test, orbel.New)
	client.Post("/v1/ratios", orbel.JSON{"ratio": math.Inf(1)})
	test.failed(t, "cannot encode the body: json: unsupported value: +Inf")

	client.Get("/health", "X-Request-Id")
	test.failed(t, `GET /health: the headers come in pairs, name then value: ["X-Request-Id"]`)

	if client.App() == nil {
		t.Error("the client has no API")
	}

	var number int

	client.Get("/missing").Decode(&number)

	if len(test.failures) != 1 {
		t.Errorf("Decode of a problem into an int did not fail the test")
	}
}

func TestConfigFailsTheTestOnAWrongSetting(t *testing.T) {
	t.Setenv("APP_DEBUG", "ture")

	test := &recorder{TB: t}

	orbeltest.Config(test)
	test.failed(t, `cannot read the configuration: config: APP_DEBUG must be true or false, not "ture"`)
}

// echo is an API whose POST /v1/echo answers the headers A and B.
func echo(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		orbel.Post(r, "/echo", func(r *orbel.Request, _ orbel.None) (any, error) {
			return orbel.JSON{"a": r.Header.Get("A"), "b": r.Header.Get("B")}, nil
		})
	})

	return app, nil
}

func TestTheClientSendsJSONAndItsHeaders(t *testing.T) {
	client := orbeltest.New(t, echo)

	var echoed struct {
		Body map[string]string `json:"data"`
	}

	response := client.Post("/v1/echo", orbel.JSON{}, "A", "1", "B", "2")
	response.Decode(&echoed)

	if response.Status != http.StatusOK || echoed.Body["a"] != "1" || echoed.Body["b"] != "2" {
		t.Errorf("response = %d %s, want both headers echoed", response.Status, response.Body)
	}
}
