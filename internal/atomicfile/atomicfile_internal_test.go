package atomicfile

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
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
	contents := []string{"[1]", "[1,2]"}
	got := make([]string, len(contents))

	for i, content := range contents {
		got[i] = writeAndRead(t, dir, content)
	}

	if !slices.Equal(got, contents) {
		t.Errorf("files = %v, want %v", got, contents)
	}

	noTemporaryFile(t, dir)
}

// writeAndRead writes the content to users.json in dir and returns what the file then holds.
func writeAndRead(t *testing.T, dir, content string) string {
	t.Helper()

	if err := Write(dir, "users.json", []byte(content)); err != nil {
		t.Fatal(err)
	}

	got, _ := fs.ReadFile(os.DirFS(dir), "users.json")

	return string(got)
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
	wrote := slices.DeleteFunc([]os.FileMode{0o300, 0o500}, func(mode os.FileMode) bool {
		return Write(folderOfMode(t, mode), "users.json", nil) != nil
	})

	if len(wrote) > 0 {
		t.Errorf("Write wrote in folders of modes %o", wrote)
	}
}

// folderOfMode is a new folder with the mode.
func folderOfMode(t *testing.T, mode os.FileMode) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), "data")

	if err := os.Mkdir(dir, mode); err != nil {
		t.Fatal(err)
	}

	return dir
}

func TestWriteReportsAFolderItCannotOpenToFlush(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads and writes any folder")
	}

	if err := write(writeOnlyRoot(t), "users.json", nil); err == nil {
		t.Error("write wrote in a folder it cannot flush")
	}
}

// writeOnlyRoot is a folder opened, then made write-only: it cannot be opened again to flush it.
func writeOnlyRoot(t *testing.T) *os.Root {
	t.Helper()

	dir := folderOfMode(t, 0o700)
	folder := openRoot(t, dir)

	if err := os.Chmod(dir, 0o200); err != nil {
		t.Fatal(err)
	}

	return folder
}

// openRoot opens the folder until the end of the test.
func openRoot(t *testing.T, dir string) *os.Root {
	t.Helper()

	folder, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = folder.Close() })

	return folder
}
