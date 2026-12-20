//go:build unix

package console_test

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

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

func TestServeStopsWithZeroOnSIGTERM(t *testing.T) {
	t.Setenv("PORT", "0")

	application := built(t, app)
	log := &logs{}
	application.Log = slog.New(slog.NewTextHandler(log, nil))
	done := make(chan int, 1)

	go func() { done <- console.New(application, []string{"serve"}, &bytes.Buffer{}, nil).Run(t.Context()) }()

	// The server listens for SIGTERM before it logs that it serves.
	for !log.contains("Serving") {
		select {
		case code := <-done:
			t.Fatalf("serve stopped with %d before serving", code)
		case <-time.After(time.Millisecond):
		}
	}

	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	if code := <-done; code != 0 {
		t.Errorf("serve = %d, want 0", code)
	}
}
