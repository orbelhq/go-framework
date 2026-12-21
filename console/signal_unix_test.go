//go:build unix

package console_test

import (
	"log/slog"
	"os"
	"syscall"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/console"
)

func TestRunStopsTheCommandOnSIGTERM(t *testing.T) {
	t.Setenv("PORT", "0")

	log := &logs{}
	build := func() (*orbel.App, error) {
		application, err := app()
		if err != nil {
			return nil, err
		}

		application.Log = slog.New(slog.NewTextHandler(log, nil))

		return application, nil
	}
	done := make(chan int, 1)

	go func() { done <- console.Run(build, []string{"serve"}) }()

	waitServing(t, log, done)

	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	if code := <-done; code != 0 {
		t.Errorf("serve = %d after SIGTERM, want 0", code)
	}
}
