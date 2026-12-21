package atomicfile

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func noTemporaryFile(t *testing.T, dir string) {
	t.Helper()

	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

func TestWriteReplacesTheFileWhole(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")

	for _, content := range []string{"[1]", "[1,2]"} {
		if err := Write(dir, "users.json", []byte(content)); err != nil {
			t.Fatal(err)
		}

		if got, _ := fs.ReadFile(os.DirFS(dir), "users.json"); string(got) != content {
			t.Errorf("file = %s, want %s", got, content)
		}
	}

	noTemporaryFile(t, dir)
}

func TestWriteLeavesNoTemporaryFileWhenTheRenameFails(t *testing.T) {
	dir := t.TempDir()

	// A folder with content at the name: the temporary file cannot take its place.
	if err := os.MkdirAll(filepath.Join(dir, "users.json", "kept"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := Write(dir, "users.json", []byte("[]")); err == nil {
		t.Error("Write replaced a folder")
	}

	noTemporaryFile(t, dir)
}

func TestWriteReportsAFolderItCannotCreate(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")

	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := Write(filepath.Join(file, "data"), "users.json", nil); err == nil {
		t.Error("Write wrote under a file")
	}
}

func TestWriteReportsAFolderItCannotUse(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads and writes any folder")
	}

	// Write-only, the folder cannot be opened; read-only, no file can be created in it. It stays empty, so the test
	// removes it.
	for _, mode := range []os.FileMode{0o300, 0o500} {
		dir := filepath.Join(t.TempDir(), "data")

		if err := os.Mkdir(dir, mode); err != nil {
			t.Fatal(err)
		}

		if err := Write(dir, "users.json", nil); err == nil {
			t.Errorf("Write wrote in a folder of mode %o", mode)
		}
	}
}

func TestWriteReportsAFolderItCannotOpenToFlush(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads and writes any folder")
	}

	dir := filepath.Join(t.TempDir(), "data")

	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	folder, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = folder.Close() })

	// Once write-only, the folder open since cannot be opened to flush it.
	if err := os.Chmod(dir, 0o200); err != nil {
		t.Fatal(err)
	}

	if err := write(folder, "users.json", nil); err == nil {
		t.Error("write wrote in a folder it cannot flush")
	}
}
