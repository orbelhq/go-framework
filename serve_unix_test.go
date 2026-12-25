//go:build unix

package orbel_test

import (
	"log/slog"
	"os"
	"syscall"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework/v3"
)

// served runs Serve on a free port in an empty folder, with its log on the channel.
func served(t *testing.T, log servingLog) <-chan error {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("PORT", "0")
	t.Setenv("DATABASE_URL", "sqlite::memory:")

	stopped := make(chan error, 1)
	configure := func(cfg *orbel.Config) { cfg.Logger = slog.New(slog.NewJSONHandler(log, nil)) }

	go func() { stopped <- orbel.Serve(api, configure) }()

	return stopped
}

func TestServeRunsTheAPIUntilASIGTERM(t *testing.T) {
	log := make(servingLog, 1)
	stopped := served(t, log)
	answersHealth(t, log.address(t, stopped)+"/health")

	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	if err := stoppedWithin(stopped, 5*time.Second); err != nil {
		t.Errorf("Serve() = %v after SIGTERM, want nil", err)
	}
}

func TestServeReturnsTheMistakesOfTheStart(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DATABASE_URL", "oracle://localhost")

	if err := orbel.Serve(api); err == nil {
		t.Error("Serve() started on an unknown database")
	}

	t.Setenv("PORT", "none")

	if err := orbel.Serve(api); err == nil {
		t.Error("Serve() started on a port that is no number")
	}
}
