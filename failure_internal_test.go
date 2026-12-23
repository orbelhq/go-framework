package orbel

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/v2/database"
)

// stoppedError is the error of PostgreSQL when its server stops during a statement.
type stoppedError struct{}

func (stoppedError) Error() string    { return "terminating connection due to administrator command" }
func (stoppedError) SQLState() string { return "57P01" }

func TestALostConnectionNeverAsksToSendTheChangeAgain(t *testing.T) {
	config := Config{Logger: slog.New(slog.DiscardHandler)}
	app := assemble(config.withDefaults(), &database.DB{DB: nil, Dialect: database.Postgres})
	recorder := httptest.NewRecorder()

	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/users", nil)
	app.writeError(recorder, request, stoppedError{})

	if recorder.Code != http.StatusServiceUnavailable || recorder.Header().Get("Retry-After") != "" ||
		!strings.Contains(recorder.Body.String(), "Read what is stored before you send a change again.") {
		t.Errorf("a lost connection answers %d, %v, %s", recorder.Code, recorder.Header(), recorder.Body)
	}
}
