package orbel_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework"
)

// servingLog is a log that sends the address of the "serving" line.
type servingLog chan string

func (l servingLog) Write(line []byte) (int, error) {
	var entry struct {
		Message string `json:"msg"`
		Address string `json:"address"`
	}

	if json.Unmarshal(line, &entry) == nil && entry.Message == "serving" {
		l <- entry.Address
	}

	return len(line), nil
}

// address waits for the address that the server logs, and fails the test when Run returns first.
func (l servingLog) address(t *testing.T, stopped <-chan error) string {
	t.Helper()

	select {
	case address := <-l:
		return address
	case err := <-stopped:
		t.Fatalf("Run() = %v before serving", err)

		return ""
	}
}

func TestRunServesUntilTheContextEnds(t *testing.T) {
	serving := make(servingLog, 1)
	app := built(t, configured(api, func(cfg *orbel.Config) {
		cfg.Address, cfg.Logger = "127.0.0.1:0", slog.New(slog.NewJSONHandler(serving, nil))
	}))
	ctx, stop := context.WithCancel(t.Context())
	stopped := running(ctx, app)
	answersHealth(t, serving.address(t, stopped)+"/health")
	stop()

	if err := stoppedWithin(stopped, 5*time.Second); err != nil {
		t.Errorf("Run() = %v after the context ended, want nil", err)
	}
}

// errStillRunning is the error of an API that keeps running after its context ended.
var errStillRunning = errors.New("still running")

// running runs the API in the background, and gives the channel of the error of Run.
func running(ctx context.Context, app *orbel.App) <-chan error {
	stopped := make(chan error, 1)

	go func() { stopped <- app.Run(ctx) }()

	return stopped
}

// stoppedWithin is the error of Run once it returns, or errStillRunning after the timeout.
func stoppedWithin(stopped <-chan error, timeout time.Duration) error {
	select {
	case err := <-stopped:
		return err
	case <-time.After(timeout):
		return errStillRunning
	}
}

func TestRunReturnsTheErrorOfTheServer(t *testing.T) {
	app := built(t, configured(api, func(cfg *orbel.Config) { cfg.Address = "127.0.0.1:-1" }))

	if err := app.Run(t.Context()); err == nil {
		t.Error("Run() served on port -1")
	}
}

// answersHealth waits up to two seconds for the server to answer 200 on the URL, and fails the test otherwise.
func answersHealth(t *testing.T, url string) {
	t.Helper()

	request, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if status := awaitedStatus(request); status != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200", url, status)
	}
}

// awaitedStatus is the status of the answer to the request, sent again for up to two seconds while the server does
// not answer.
func awaitedStatus(request *http.Request) int {
	status := statusOf(request)

	for try := 1; try < 40 && status == 0; try++ {
		time.Sleep(50 * time.Millisecond)
		status = statusOf(request)
	}

	return status
}

// statusOf is the status of the answer to the request, 0 when the server does not answer.
func statusOf(request *http.Request) int {
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return 0
	}

	_ = response.Body.Close()

	return response.StatusCode
}
