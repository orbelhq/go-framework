//go:build unix

package console_test

import (
	"os"
	"syscall"
	"testing"

	"github.com/orbelhq/go-framework/console"
)

func TestRunStopsTheCommandOnSIGTERM(t *testing.T) {
	log := &logs{}
	done := make(chan int, 1)

	go func() { done <- console.Run(logged(log), []string{"serve"}) }()

	waitServing(t, log, done)

	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	if code := <-done; code != 0 {
		t.Errorf("serve = %d after SIGTERM, want 0", code)
	}
}
