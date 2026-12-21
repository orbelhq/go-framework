package console

import (
	"os"
	"testing"
)

// scratchProject is a project in a new folder, closed at the end of the test.
func scratchProject(t *testing.T) project {
	t.Helper()

	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = root.Close() })

	return project{root: root}
}
