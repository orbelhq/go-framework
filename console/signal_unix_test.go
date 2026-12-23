//go:build unix

package console_test

import (
	"os"
	"syscall"
	"testing"

	"github.com/orbelhq/go-framework/v2/console"
)

func TestRunStopsTheCommandOnSIGTERM(t *testing.T) {
	emptyFolder(t)

	address := anyPort(t)
	done := background(func() int { return console.Run(api, []string{"serve"}) })

	waitServing(t, address, done)

	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	if code := <-done; code != 0 {
		t.Errorf("serve = %d after SIGTERM, want 0", code)
	}
}
