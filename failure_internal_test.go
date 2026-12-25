package orbel

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/v3/database"
	"github.com/orbelhq/go-framework/v3/store"
)

// stoppedError is the error of PostgreSQL when its server stops during a statement.
type stoppedError struct{}

func (stoppedError) Error() string    { return "terminating connection due to administrator command" }
func (stoppedError) SQLState() string { return "57P01" }

func TestALostConnectionNeverAsksToSendTheChangeAgain(t *testing.T) {
	config := Config{Logger: slog.New(slog.DiscardHandler)}
	db := &database.DB{DB: nil, Dialect: database.Postgres}
	app := assemble(config.withDefaults(), db, db)
	recorder := httptest.NewRecorder()

	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/users", nil)
	app.writeError(recorder, request, stoppedError{})

	if recorder.Code != http.StatusServiceUnavailable || recorder.Header().Get("Retry-After") != "" ||
		!strings.Contains(recorder.Body.String(), "Read what is stored before you send a change again.") {
		t.Errorf("a lost connection answers %d, %v, %s", recorder.Code, recorder.Header(), recorder.Body)
	}
}

func TestAnUnknownSortFieldIsAnswered422(t *testing.T) {
	config := Config{Logger: slog.New(slog.DiscardHandler)}
	db := &database.DB{DB: nil, Dialect: database.SQLite}
	app := assemble(config.withDefaults(), db, db)
	recorder := httptest.NewRecorder()

	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/users", nil)
	app.writeError(recorder, request, &store.UnknownSortError{Model: "User", Field: "email"})

	if recorder.Code != http.StatusUnprocessableEntity || !strings.Contains(recorder.Body.String(), "sort") {
		t.Errorf("an unknown sort field answers %d, %s, want 422 on the sort field", recorder.Code, recorder.Body)
	}
}

// left is a request whose client left.
func left(t *testing.T) *http.Request {
	t.Helper()

	ctx, leave := context.WithCancel(t.Context())
	leave()

	return httptest.NewRequestWithContext(ctx, http.MethodGet, "/v1/users", nil)
}

func TestAClientThatLeftIsNoErrorOfTheServer(t *testing.T) {
	for err, line := range map[error]string{
		context.Canceled: "level=DEBUG msg=\"request cancelled\" error=\"context canceled\"",
		errors.New("Error 1062 (23000): Duplicate entry 'ada' for key 'x'"): "Duplicate entry [hidden] for key",
		&panicError{value: "a bug"}:                                         "level=ERROR msg=\"internal error\"",
	} {
		var log bytes.Buffer

		app := newApp(t, func(cfg *Config) {
			cfg.Logger = slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug}))
		})
		recorder := httptest.NewRecorder()
		app.writeError(recorder, left(t), err)

		if !strings.Contains(log.String(), line) || strings.Count(log.String(), "level=") != 1 {
			t.Errorf("after %v, status %d and log = %s, want %s", err, recorder.Code, log.String(), line)
		}
	}
}

func TestARequestCutByItsOwnDeadlineIsAnErrorOfTheServer(t *testing.T) {
	ctx, stop := context.WithTimeout(t.Context(), 0)
	defer stop()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(ctx, http.MethodGet, "/v1/users", nil)
	newApp(t, func(*Config) {}).writeError(recorder, request, context.DeadlineExceeded)

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500: the client still waits", recorder.Code)
	}
}
