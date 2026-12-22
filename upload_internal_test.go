package orbel

import (
	"errors"
	"os"
	"testing"
	"testing/iotest"
)

func openRoot(t *testing.T) *os.Root {
	t.Helper()

	folder, err := os.OpenRoot(t.TempDir())

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = folder.Close() })

	return folder
}

func TestAnUploadThatFailsWhileCopyingLeavesNoFile(t *testing.T) {
	folder := openRoot(t)
	broken := errors.New("connection lost")
	err := create(folder, "avatar.png", iotest.ErrReader(broken))
	_, missing := folder.Stat("avatar.png")

	if !errors.Is(err, broken) || !errors.Is(missing, os.ErrNotExist) {
		t.Errorf("create = %v, stat = %v; want the copy error and no file", err, missing)
	}
}
