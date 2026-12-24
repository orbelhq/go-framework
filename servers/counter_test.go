package servers_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/orbeltest"
)

// createShared is the migration that orbel.DatabaseCounter documents, and a table with a unique email.
const createShared = `CREATE TABLE counters (
	id VARCHAR(64) PRIMARY KEY, hits BIGINT NOT NULL, expires_at BIGINT NOT NULL
);
CREATE INDEX counters_expires_at ON counters (expires_at);
CREATE TABLE members (email VARCHAR(80) PRIMARY KEY, age INTEGER);
`

func TestTheRequestsAtOnceOfAClientAreAllCounted(t *testing.T) {
	inProject(t, createShared)

	counter := orbel.NewDatabaseCounter(orbeltest.New(t, empty).App())
	counts := make(chan int, 8)

	errs := atOnce(func() error {
		count, err := counter.Hit(context.WithoutCancel(t.Context()), "ada", time.Hour)
		counts <- count

		return errors.Join(err, counter.DeleteExpired(context.WithoutCancel(t.Context())))
	})

	close(counts)

	if got, err := sorted(counts), errors.Join(errs...); err != nil || !slices.Equal(got, []int{1, 2, 3, 4, 5, 6, 7, 8}) {
		t.Errorf("counts = %v, %v, want each number once", got, err)
	}
}

// sorted are the numbers of a closed channel, the smallest first.
func sorted(numbers <-chan int) []int {
	all := make([]int, 0, cap(numbers))
	for number := range numbers {
		all = append(all, number)
	}

	slices.Sort(all)

	return all
}

func TestARequestDoesNotWaitForAPurge(t *testing.T) {
	// Without its index, the purge reads every row.
	inProject(t, "CREATE TABLE sessions (id VARCHAR(64) PRIMARY KEY, content TEXT NOT NULL, expires_at BIGINT NOT NULL);")

	app := orbeltest.New(t, withSessions).App()
	purge := purgeHeld(t, app)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)

	defer cancel()

	if _, err := app.Sessions().Start(ctx, "7", "Ada"); err != nil {
		t.Errorf("a session started during a purge = %v", err)
	}

	if err := purge(); err != nil {
		t.Errorf("the purge = %v", err)
	}
}

// purgeHeld starts to delete two expired sessions, the second one held by a transaction, and returns the function that
// lets the purge end.
func purgeHeld(t *testing.T, app *orbel.App) func() error {
	t.Helper()

	_, fillErr := app.DB().ExecContext(t.Context(),
		"INSERT INTO sessions (id, content, expires_at) VALUES ('y', '1', 1), ('z', '1', 1)")

	holder, err := app.DB().BeginTx(t.Context(), nil)
	if err := errors.Join(fillErr, err); err != nil {
		t.Fatal(err)
	}

	_, holdErr := holder.ExecContext(t.Context(), "UPDATE sessions SET content = '2' WHERE id = 'z'")
	done := make(chan error, 1)

	go func() { done <- orbel.NewDatabaseSessions(app).DeleteExpired(context.WithoutCancel(t.Context())) }()

	time.Sleep(300 * time.Millisecond)

	return func() error { return errors.Join(holdErr, holder.Commit(), <-done) }
}

// empty is an API without routes.
func empty(*orbel.App) {}

func TestTheLogHidesTheValueThatTheServerRefused(t *testing.T) {
	inProject(t, createShared)

	for _, statement := range []string{
		"INSERT INTO members (email) VALUES ('secret@example.com'), ('secret@example.com')",
		"INSERT INTO members (email, age) VALUES ('ada', 'secret@example.com')",
	} {
		if log := logOf(t, statement); !strings.Contains(log, "internal error") || strings.Contains(log, "secret") {
			t.Errorf("the log of %s = %s, want its error without the value", statement, log)
		}
	}
}

// logOf is the log of a request whose handler returns the error of the statement.
func logOf(t *testing.T, statement string) string {
	t.Helper()

	var log bytes.Buffer

	declare := func(app *orbel.App) {
		app.Version(1, orbel.Routes{orbel.Get("/fail", func(r *orbel.Request, _ orbel.None) (orbel.None, error) {
			_, err := app.DB().ExecContext(r.Context(), statement)

			return orbel.None{}, err
		})})
	}
	client := orbeltest.New(t, declare, func(cfg *orbel.Config) { cfg.Logger = slog.New(slog.NewTextHandler(&log, nil)) })

	if response := client.Get("/v1/fail"); response.Status != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", response.Status)
	}

	return log.String()
}
