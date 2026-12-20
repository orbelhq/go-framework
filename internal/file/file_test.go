package file_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/orbelhq/go-framework/internal/file"
)

func TestWriteReplacesTheFileWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tables", "users.json")

	for _, content := range []string{"[1]", "[1,2]"} {
		if err := file.Write(path, []byte(content)); err != nil {
			t.Fatal(err)
		}

		if got, _ := os.ReadFile(filepath.Clean(path)); string(got) != content {
			t.Errorf("file = %s, want %s", got, content)
		}
	}

	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*.tmp")); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

func TestWriteReportsWhatTheDiskRefusesAndLeavesNoTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	notADir := filepath.Join(dir, "file")

	if err := os.WriteFile(notADir, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := file.Write(filepath.Join(notADir, "users.json"), nil); err == nil {
		t.Error("Write wrote under a file")
	}

	// A folder with content at the path: the temporary file cannot take its place.
	if err := os.MkdirAll(filepath.Join(dir, "users.json", "kept"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := file.Write(filepath.Join(dir, "users.json"), []byte("[]")); err == nil {
		t.Error("Write replaced a folder")
	}

	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

func TestWriteReportsAFolderItCannotWriteIn(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes in any folder")
	}

	dir := filepath.Join(t.TempDir(), "locked")

	if err := os.Mkdir(dir, 0o500); err != nil {
		t.Fatal(err)
	}

	if err := file.Write(filepath.Join(dir, "users.json"), nil); err == nil {
		t.Error("Write wrote in a folder without write permission")
	}
}
