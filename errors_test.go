package orbel_test

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/orbeltest"
	"github.com/orbelhq/go-framework/v2/problem"
)

func TestAnInvalidUserIsRejectedWith422(t *testing.T) {
	want(t, orbeltest.New(t, api).Post("/v1/users", orbel.JSON{"email": "not-an-email"}),
		status(http.StatusUnprocessableEntity), header("Content-Type", "application/problem+json"),
		body("detail", "The request is invalid."), body("errors", map[string]any{
			"email": []string{"The email field must be a valid email address."},
			"name":  []string{"The name field is required."},
		}))
}

func TestAnEmailIsUsedOnlyOnce(t *testing.T) {
	client := withAdaAndAlan(t)
	taken := body("errors.email", []string{"The email field is already taken."})

	want(t, client.Post("/v1/users", CreateParams{Email: "ada@example.com", Name: "Other"}),
		status(http.StatusUnprocessableEntity), taken)
	want(t, client.Patch("/v1/users/2", orbel.JSON{"email": "ada@example.com"}), status(http.StatusUnprocessableEntity),
		taken)
	want(t, client.Patch("/v1/users/1", orbel.JSON{"email": "ada@example.com"}), status(http.StatusOK))
}

// race sends requests at once and counts their answers by status.
type race struct {
	lock   sync.Mutex
	counts map[int]int
}

// run sends the request of each number from 0 at once.
func (r *race) run(requests int, send func(number int) *orbeltest.Response) {
	var wait sync.WaitGroup

	r.counts = map[int]int{}

	for number := range requests {
		wait.Go(func() { r.count(send(number).Status) })
	}

	wait.Wait()
}

func (r *race) count(status int) {
	r.lock.Lock()
	defer r.lock.Unlock()

	r.counts[status]++
}

func TestManyCreatesOfOneEmailAtOnceStoreOneUser(t *testing.T) {
	client := orbeltest.New(t, api)

	var creates race

	creates.run(50, func(int) *orbeltest.Response {
		return client.Post("/v1/users", CreateParams{Email: "ada@example.com", Name: "Ada"})
	})

	got := []int{creates.counts[http.StatusCreated], creates.counts[http.StatusUnprocessableEntity]}
	if !slices.Equal(got, []int{1, 49}) {
		t.Errorf("answers by status = %v, want one 201 and 49 of 422", creates.counts)
	}
}

func TestErrorsAreProblemDetails(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/v1/conflict"), status(409), body("title", "Conflict"), body("detail", "Taken."))
	want(t, client.Get("/v1/refused"), status(409), body("detail", "The order is already paid."))
	want(t, client.Get("/v1/crash"), status(500), body("detail", nil))
	want(t, client.Get("/v1/panic"), status(500), body("detail", nil), header("X-Content-Type-Options", "nosniff"))
}

func TestAProblemNamesTheRequestThatGotIt(t *testing.T) {
	client := orbeltest.New(t, serving(
		orbel.Get("/taken", failing(problem.New(http.StatusConflict, "Taken."))),
		orbel.Get("/own", failing(problem.New(http.StatusConflict, "Taken.").WithExtension("instance", "/orders/7"))),
		orbel.Get("/odd", failing(problem.New(http.StatusConflict, "Taken.").WithExtension("odd", make(chan int)))),
	))

	want(t, client.Get("/v1/taken", "X-Request-Id", "abc"), body("instance", "urn:orbel:request:abc"))
	want(t, client.Get("/v1/own", "X-Request-Id", "abc"), body("instance", "/orders/7"))
	want(t, client.Get("/v1/odd", "X-Request-Id", "abc"), status(500), body("instance", "urn:orbel:request:abc"))
}

func TestDebugShowsTheMessageOfAnInternalErrorAndLogsTheStackOfAPanic(t *testing.T) {
	var log bytes.Buffer

	client := orbeltest.New(t, api, inDebug, logging(&log))

	want(t, client.Get("/v1/crash"), status(500), body("detail", "database password leaked"))
	want(t, client.Get("/v1/panic"), status(500), body("detail", "panic: index out of range"))
	holdsAll(t, log.String(), "stack=", "runtime/debug.Stack")
}

func TestAnAbortedHandlerStillAbortsTheConnection(t *testing.T) {
	for _, abort := range []error{http.ErrAbortHandler, fmt.Errorf("client gone: %w", http.ErrAbortHandler)} {
		aborts(t, built(t, serving(orbel.Get("/abort", func(*orbel.Request, orbel.None) (any, error) { panic(abort) }))))
	}
}

// aborts checks that GET /v1/abort panics with http.ErrAbortHandler, so that net/http stops the connection.
func aborts(t *testing.T, app *orbel.App) {
	t.Helper()

	defer func() {
		if got, _ := recover().(error); !errors.Is(got, http.ErrAbortHandler) {
			t.Errorf("recover() = %v, want http.ErrAbortHandler", got)
		}
	}()

	app.ServeHTTP(httptest.NewRecorder(), bare(t, http.MethodGet, "/v1/abort"))
}

func TestTheCauseOfAServerProblemIsLoggedNotShown(t *testing.T) {
	var log bytes.Buffer

	client := orbeltest.New(t, serving(
		orbel.Get("/busy", failing(problem.New(http.StatusServiceUnavailable, "Try again later.").
			WithHeader("Retry-After", "30").WithCause(errors.New("the disk is full")))),
		orbel.Get("/taken", failing(problem.New(http.StatusConflict, "Taken.").WithCause(errors.New("unique email")))),
	), logging(&log))
	response := client.Get("/v1/busy")
	want(t, response, status(http.StatusServiceUnavailable), header("Retry-After", "30"),
		body("detail", "Try again later."))
	want(t, client.Get("/v1/taken"), status(http.StatusConflict))

	// The body never shows the cause; the log holds the cause of the 503, not the one of the 409.
	got := []bool{strings.Contains(string(response.Body), "disk"), strings.Contains(log.String(), "the disk is full"),
		strings.Contains(log.String(), "unique email")}
	if !slices.Equal(got, []bool{false, true, false}) {
		t.Errorf("body %s, log %q", response.Body, log.String())
	}
}

func TestABodyThatJSONCannotEncodeIsALoggedInternalError(t *testing.T) {
	var log bytes.Buffer

	client := orbeltest.New(t, serving(
		orbel.Get("/infinite", answering(orbel.JSON{"ratio": math.Inf(1)})),
		orbel.Get("/infinite-problem", failing(problem.New(http.StatusConflict, "Taken.").
			WithExtension("ratio", math.Inf(1)))),
	), logging(&log))

	for _, path := range []string{"/v1/infinite", "/v1/infinite-problem"} {
		want(t, client.Get(path), status(http.StatusInternalServerError),
			header("Content-Type", "application/problem+json"), body("title", "Internal Server Error"))
	}

	holdsAll(t, log.String(), `msg="internal error"`, `msg="unencodable response"`)
}

func TestAJSONResponseEscapesHTML(t *testing.T) {
	created := orbeltest.New(t, api).Post("/v1/users", CreateParams{Email: "ada@example.com", Name: "<b>Ada & co</b>"})

	holdsAll(t, string(created.Body), `"\u003cb\u003eAda \u0026 co\u003c/b\u003e"`)
}

func TestALockedDatabaseAnswers503(t *testing.T) {
	client := orbeltest.New(t, api, func(cfg *orbel.Config) {
		cfg.DatabaseURL += "?_pragma=busy_timeout(0)"
	})

	lock, err := client.App().DB().BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = lock.Rollback() }()

	want(t, client.Post("/v1/users", CreateParams{Email: "ada@example.com", Name: "Ada"}),
		status(http.StatusServiceUnavailable), header("Retry-After", "1"),
		body("detail", "The API is busy. Try again in a moment."))
}

// closedError is an error of a domain that imports nothing of Orbel.
type closedError struct{ status string }

func (e *closedError) Error() string { return "The order is " + e.status + "." }

func TestAProblemIsGivenToTheErrorsOfADomain(t *testing.T) {
	closed := &closedError{"paid"}
	client := orbeltest.New(t, func(app *orbel.App) {
		app.Problems(orbel.ProblemOf[*closedError](409).WithType("https://example.com/closed", "The order is closed"))
		app.Version(1, orbel.Routes{
			orbel.Get("/closed", failing(fmt.Errorf("pay: %w", closed))),
			orbel.Get("/crash", failing(errors.New("no rule knows it"))),
			orbel.Get("/named", failing(problem.New(410, "Gone.").WithType("", "It left").WithCause(closed))),
		})
	})

	want(t, client.Get("/v1/closed"), status(409), body("type", "https://example.com/closed"),
		body("title", "The order is closed"), body("detail", "The order is paid."))
	want(t, client.Get("/v1/crash"), status(500), body("type", "about:blank"))
	want(t, client.Get("/v1/named"), status(410), body("type", "about:blank"), body("title", "It left"))
}

// errStale is an error of a domain that has nothing to say beside its message.
var errStale = errors.New("the order has changed")

func TestAProblemIsGivenToOneErrorOfADomain(t *testing.T) {
	client := orbeltest.New(t, func(app *orbel.App) {
		app.Problems(orbel.ProblemIs(errStale, 412).WithType("https://example.com/stale", "The order is stale"))
		app.Version(1, orbel.Routes{
			orbel.Get("/bare", failing(errStale)),
			orbel.Get("/wrapped", failing(fmt.Errorf("pay the order 7 of a table: %w", errStale))),
			orbel.Get("/like", failing(errors.New(errStale.Error()))),
		})
	})

	for _, path := range []string{"/v1/bare", "/v1/wrapped"} {
		want(t, client.Get(path), status(412), body("type", "https://example.com/stale"),
			body("title", "The order is stale"), body("detail", "the order has changed"))
	}

	want(t, client.Get("/v1/like"), status(500))
}

func TestARuleThatAnswersAnErrorOfTheServerStopsTheStart(t *testing.T) {
	type wrapping interface {
		error
		Unwrap() error
	}

	got := refusal(t, func(app *orbel.App) {
		app.Problems(orbel.ProblemOf[*closedError](500), orbel.ProblemIs(errStale, 399))
		app.Problems(orbel.ProblemOf[error](404), orbel.ProblemOf[wrapping](404), orbel.ProblemIs(nil, 404))
	})

	holdsAll(t, got, "*orbel_test.closedError is answered with a status from 400 to 499, not 500",
		`the error "the order has changed" is answered with a status from 400 to 499, not 399`,
		"ProblemOf[error] would show every internal error to the client",
		"ProblemOf[orbel_test.wrapping] would show", "ProblemIs needs an error, not nil")
}

// failures are the errors of a form: errors that Go cannot compare.
type failures []string

func (f failures) Error() string { return strings.Join(f, ", ") }

func TestAnErrorHasOneProblem(t *testing.T) {
	got := refusal(t, func(app *orbel.App) {
		app.Problems(orbel.ProblemOf[*closedError](409), orbel.ProblemIs(errStale, 409))
		app.Problems(orbel.ProblemOf[*closedError](404), orbel.ProblemIs(errStale, 412))
	})
	holdsAll(t, got, "*orbel_test.closedError has two problems", `the error "the order has changed" has two problems`)

	built(t, func(app *orbel.App) {
		app.Problems(orbel.ProblemIs(errStale, 409), orbel.ProblemIs(errors.New(errStale.Error()), 409))
		app.Problems(orbel.ProblemIs(failures{"a"}, 409), orbel.ProblemIs(failures{"a"}, 409))
	})
}

func TestAStatusHasTheHeaderThatItNeeds(t *testing.T) {
	client := orbeltest.New(t, serving(
		orbel.Get("/401", failing(problem.New(401, "Sign in."))),
		orbel.Get("/basic", failing(problem.New(401, "Sign in.").WithHeader("WWW-Authenticate", "Basic"))),
		orbel.Get("/405", failing(problem.New(405, "Not today."))),
		orbel.Get("/allowed", failing(problem.New(405, "Not today.").WithHeader("Allow", "PUT"))),
	), inDebug)

	want(t, client.Get("/v1/401"), status(401), values("WWW-Authenticate", "Bearer"))
	want(t, client.Get("/v1/basic"), status(401), values("WWW-Authenticate", "Basic"))
	want(t, client.Get("/v1/405"), status(500))
	want(t, client.Get("/v1/allowed"), status(405), header("Allow", "PUT"))
}
