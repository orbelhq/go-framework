package console

import (
	"os"
	"strings"
	"testing"
)

func TestASourceThatAnEditBreaksIsNotWritten(t *testing.T) {
	source, err := parseGo("routes/v1.go", []byte("package routes\n\nfunc V1() {}\n"))
	if err != nil {
		t.Fatal(err)
	}

	source.appendTo(source.function("V1"), "broken(")

	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = root.Close() })

	err = project{root: root}.writeSource("v1.go", source)
	if err == nil || !strings.HasPrefix(err.Error(), "routes/v1.go: ") {
		t.Errorf("writeSource = %v, want the error of the file", err)
	}
}
