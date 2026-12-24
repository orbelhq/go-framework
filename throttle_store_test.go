package orbel_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/orbeltest"
)

// createCounters is the migration that DatabaseCounter documents.
const createCounters = "CREATE TABLE counters (id VARCHAR(64) PRIMARY KEY, hits BIGINT NOT NULL, " +
	"expires_at BIGINT NOT NULL)"

// limited is an API that allows two requests an hour, counted in its database.
func limited(app *orbel.App) {
	app.RateCounter(orbel.NewDatabaseCounter(app))
	app.Use(app.Throttle(2, time.Hour))
}

// sharedLimit is a client of the limited API, with the table of its counts.
func sharedLimit(t *testing.T) *orbeltest.Client {
	t.Helper()

	client := orbeltest.New(t, limited)
	if _, err := client.App().DB().ExecContext(t.Context(), createCounters); err != nil {
		t.Fatal(err)
	}

	return client
}

func TestTheInstancesOfAnAPIShareTheCountsOfTheirDatabase(t *testing.T) {
	first := sharedLimit(t)

	second, err := orbel.New(first.App().Config(), limited)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = second.Close() }()

	want(t, first.Get("/a"), status(http.StatusNotFound), remaining("1"))

	recorder := httptest.NewRecorder()
	request := bare(t, http.MethodGet, "/a")
	second.ServeHTTP(recorder, request)
	second.ServeHTTP(recorder, request)
	want(t, first.Get("/a"), status(http.StatusTooManyRequests), remaining("0"))
}

func TestADatabaseCounterCountsEachKeyInEachWindow(t *testing.T) {
	counter := orbel.NewDatabaseCounter(sharedLimit(t).App())

	var got []int

	for _, hit := range []struct {
		key    string
		window time.Duration
	}{{"ada", time.Hour}, {"ada", time.Hour}, {"grace", time.Hour}, {"ada", 2 * time.Hour}} {
		count, err := counter.Hit(t.Context(), hit.key, hit.window)
		if err != nil {
			t.Fatal(err)
		}

		got = append(got, count)
	}

	if !slices.Equal(got, []int{1, 2, 1, 1}) {
		t.Errorf("counts = %v, want 1, 2 for a key, 1 for another key, then 1 for another window", got)
	}
}

func TestPruneDeletesTheCountsOfTheWindowsThatEnded(t *testing.T) {
	app := sharedLimit(t).App()
	_, hitErr := orbel.NewDatabaseCounter(app).Hit(t.Context(), "ada", time.Hour)
	_, oldErr := app.DB().ExecContext(t.Context(), "INSERT INTO counters (id, hits, expires_at) VALUES ('old', 9, 1)")

	var left int

	pruneErr := app.Prune(t.Context())
	readErr := app.DB().QueryRowContext(t.Context(), "SELECT COUNT(*) FROM counters").Scan(&left)

	if err := errors.Join(hitErr, oldErr, pruneErr, readErr); err != nil || left != 1 {
		t.Errorf("%d rows left, %v, want the one of the current window", left, err)
	}
}

func TestPruneSaysWhyTheCountsStay(t *testing.T) {
	app := orbeltest.New(t, limited).App()
	withoutTable := app.Prune(t.Context())
	closeErr := app.Close()
	withoutDatabase := app.Prune(t.Context())

	if closeErr != nil || withoutTable == nil || withoutDatabase == nil {
		t.Errorf("Prune without its table = %v, without its database = %v, want errors", withoutTable, withoutDatabase)
	}
}

func TestAnAPIWhoseCounterFailsIsNotReady(t *testing.T) {
	client := orbeltest.New(t, limited)

	want(t, client.Get("/ready"), status(http.StatusServiceUnavailable),
		body("detail", "What the API needs does not answer."))
	want(t, client.Get("/health"), status(http.StatusOK))
	want(t, client.Get("/a"), status(http.StatusInternalServerError))

	if err := client.App().Run(t.Context()); err == nil || !strings.Contains(err.Error(), "the counter of Throttle") {
		t.Errorf("Run() = %v, want the counter that fails", err)
	}
}

func TestAnAPIWhoseCounterAnswersIsReady(t *testing.T) {
	want(t, sharedLimit(t).Get("/ready"), status(http.StatusOK))
}

// silent is a counter that never answers.
type silent struct{}

func (silent) Hit(context.Context, string, time.Duration) (int, error) {
	return 0, errors.New("the counter is down")
}

func TestACounterThatNoThrottleUsesDoesNotStopTheAPI(t *testing.T) {
	want(t, orbeltest.New(t, func(app *orbel.App) { app.RateCounter(silent{}) }).Get("/ready"), status(http.StatusOK))
}

func TestTheCounterIsDeclaredBeforeTheFirstThrottle(t *testing.T) {
	holdsAll(t, refusal(t, func(app *orbel.App) {
		app.Use(app.Throttle(2, time.Hour))
		app.RateCounter(orbel.NewDatabaseCounter(app))
	}), "call RateCounter before the first Throttle")
}
