package console

import (
	"fmt"
	"strings"
	"testing"
)

func TestASourceThatAnEditBreaksIsNotWritten(t *testing.T) {
	source, err := parseGo("routes/v1.go", []byte("package routes\n\nfunc V1() {}\n"))
	if err != nil {
		t.Fatal(err)
	}

	source.appendLine(source.function("V1").Body.Rbrace, "broken(")

	if err := scratchProject(t).writeSource("v1.go", source); !strings.HasPrefix(fmt.Sprint(err), "routes/v1.go: ") {
		t.Errorf("writeSource = %v, want the error of the file", err)
	}
}
