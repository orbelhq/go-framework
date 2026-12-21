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
		waitTick(t, done)
	}
}

// waitTick waits a millisecond, or fails the test when the command ends first.
func waitTick(t *testing.T, done <-chan int) {
	t.Helper()

	select {
	case code := <-done:
		t.Fatalf("serve stopped with %d before serving", code)
	case <-time.After(time.Millisecond):
	}
}

// background runs the command in its own goroutine; its exit code comes on the channel.
func background(command func() int) <-chan int {
	done := make(chan int, 1)

	go func() { done <- command() }()

	return done
}

func TestServeStopsWithZeroWhenTheContextEnds(t *testing.T) {
	log := &logs{}
	server := console.New(built(t, logged(log)), []string{"serve"}).WithOutput(&bytes.Buffer{})
	ctx, stop := context.WithCancel(t.Context())
	done := background(func() int { return server.Run(ctx) })

	waitServing(t, log, done)
	stop()

	if code := <-done; code != 0 {
		t.Errorf("serve = %d, want 0", code)
	}
}
