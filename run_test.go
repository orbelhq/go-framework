package orbel_test

import (
	"context"
	"encoding/json"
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
	stopped := make(chan error, 1)

	go func() { stopped <- app.Run(ctx) }()

	if !answers(t, serving.address(t, stopped)+"/health") {
		t.Fatal("the API does not answer /health")
	}

	stop()

	select {
	case err := <-stopped:
		if err != nil {
			t.Errorf("Run() = %v after the context ended, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("Run() did not stop when the context ended")
	}
}

func TestRunReturnsTheErrorOfTheServer(t *testing.T) {
	app := built(t, configured(api, func(cfg *orbel.Config) { cfg.Address = "127.0.0.1:-1" }))

	if err := app.Run(t.Context()); err == nil {
		t.Error("Run() served on port -1")
	}
}

// answers waits up to two seconds for the server to answer 200 on the URL.
func answers(t *testing.T, url string) bool {
	t.Helper()

	request, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)

	for range 40 {
		if response, err := http.DefaultClient.Do(request); err == nil {
			_ = response.Body.Close()

			return response.StatusCode == http.StatusOK
		}

		time.Sleep(50 * time.Millisecond)
	}

	return false
}
