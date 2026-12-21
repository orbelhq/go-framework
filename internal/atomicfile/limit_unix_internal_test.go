//go:build unix

package atomicfile

import (
	"os/signal"
	"syscall"
	"testing"
)

// The tests of this package do not call t.Parallel: this one changes RLIMIT_FSIZE and SIGXFSZ for the whole process.
func TestWriteReportsADiskThatRefusesTheContent(t *testing.T) {
	var limit syscall.Rlimit

	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		t.Fatal(err)
	}

	// Past the file size limit, the process gets SIGXFSZ, which stops it unless ignored, and the write fails.
	signal.Ignore(syscall.SIGXFSZ)
	t.Cleanup(func() { signal.Reset(syscall.SIGXFSZ) })

	small := syscall.Rlimit{Cur: 1, Max: limit.Max}

	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &small); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
			t.Error(err)
		}
	})

	dir := t.TempDir()

	if err := Write(dir, "users.json", []byte("[1,2,3]")); err == nil {
		t.Error("Write reported no error for content the disk refused")
	}

	noTemporaryFile(t, dir)
}
