package console_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/console"
)

// logs is a log that the server writes while the test reads it.
type logs struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.text.Write(p)
}

func (l *logs) contains(text string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return strings.Contains(l.text.String(), text)
}

// logged is the API of the tests on any free port, logging to log.
func logged(log *logs) func(cfg orbel.Config) (*orbel.App, error) {
	return func(cfg orbel.Config) (*orbel.App, error) {
		cfg.Address, cfg.Logger = "127.0.0.1:0", slog.New(slog.NewTextHandler(log, nil))

		return app(cfg)
	}
}

// waitServing waits until the server logs that it serves, or fails the test when the command ends first.
func waitServing(t *testing.T, log *logs, done <-chan int) {
	t.Helper()

	for !log.contains("serving") {
		select {
		case code := <-done:
			t.Fatalf("serve stopped with %d before serving", code)
		case <-time.After(time.Millisecond):
		}
	}
}

func TestServeStopsWithZeroWhenTheContextEnds(t *testing.T) {
	log := &logs{}
	application := built(t, logged(log))
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan int, 1)

	go func() { done <- console.New(application, []string{"serve"}, &bytes.Buffer{}, nil).Run(ctx) }()

	waitServing(t, log, done)
	stop()

	if code := <-done; code != 0 {
		t.Errorf("serve = %d, want 0", code)
	}
}
