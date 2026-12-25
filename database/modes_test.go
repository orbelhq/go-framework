package database_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/orbelhq/go-framework/database"
)

func TestANewMigrationHasTheModesOfAnEditor(t *testing.T) {
	dir := t.TempDir()
	folder, file := editorModes(t, dir)

	created, err := database.NewMigration(filepath.Join(dir, "database", "migrations"), "create_users")
	if err != nil {
		t.Fatal(err)
	}

	wantMode(t, filepath.Join(dir, "database"), folder)
	wantMode(t, filepath.Dir(created), folder)
	wantMode(t, created, file)
}

func TestNewMigrationCleansTheFolder(t *testing.T) {
	dir := t.TempDir()

	for i, written := range []string{dir + "/migrations/", dir + "/migrations/../migrations"} {
		file := filepath.Join(dir, "migrations", fmt.Sprintf("%04d_create_users.sql", i+1))
		t.Run(written, createsAt(written, file))
	}
}

// createsAt checks that NewMigration of the folder, as written, creates the file and returns its path.
func createsAt(written, file string) func(t *testing.T) {
	return func(t *testing.T) {
		created, err := database.NewMigration(written, "create_users")
		if err != nil || created != file {
			t.Fatalf("NewMigration(%q) = %s %v, want %s", written, created, err, file)
		}

		modeOf(t, created) // fails unless the file exists
	}
}

func TestNewMigrationsAtTheSameTimeMakeTheFolderOnceAndNeverShareAFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "database", "migrations")
	made := createdAtOnce(t, dir)

	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil || !slices.Equal(made, files) {
		t.Errorf("the calls that succeed made %q, %v, want one each of %q", made, err, files)
	}
}

// createdAtOnce are the migrations that eight calls at once to NewMigration make, sorted.
func createdAtOnce(t *testing.T, dir string) []string {
	t.Helper()

	var wait sync.WaitGroup

	made := make([]string, 8)

	for i := range made {
		wait.Go(func() { made[i] = createdOrTaken(t, dir) })
	}

	wait.Wait()
	slices.Sort(made)

	return slices.DeleteFunc(made, func(file string) bool { return file == "" })
}

// createdOrTaken is the migration that NewMigration makes, "" when another call took its file.
func createdOrTaken(t *testing.T, dir string) string {
	t.Helper()

	file, err := database.NewMigration(dir, "create_users")
	if errors.Is(err, fs.ErrExist) {
		return ""
	}

	if err != nil {
		t.Error(err)
	}

	return file
}

// editorModes are the modes of a folder and a file that an editor creates in dir, 0777 and 0666 less the umask. A
// umask that leaves 0600 to a file or 0750 to a folder, the old modes, would prove nothing.
func editorModes(t *testing.T, dir string) (folder, file fs.FileMode) {
	t.Helper()
	createEditorFile(t, dir)

	folder, file = modeOf(t, filepath.Join(dir, "editor")), modeOf(t, filepath.Join(dir, "editor", "file"))
	if file == 0o600 || folder == 0o750 {
		t.Fatal("the umask leaves 0600 to a new file: run the tests with a umask such as 022")
	}

	return folder, file
}

// createEditorFile creates editor/file in dir, with the modes that an editor asks for.
func createEditorFile(t *testing.T, dir string) {
	t.Helper()

	root := openRoot(t, dir)

	if err := root.Mkdir("editor", 0o777); err != nil {
		t.Fatal(err)
	}

	if err := root.WriteFile("editor/file", nil, 0o666); err != nil {
		t.Fatal(err)
	}
}

// openRoot opens dir as a root, closed at the end of the test.
func openRoot(t *testing.T, dir string) *os.Root {
	t.Helper()

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = root.Close() })

	return root
}

// wantMode fails the test unless the path has the mode.
func wantMode(t *testing.T, path string, mode fs.FileMode) {
	t.Helper()

	if got := modeOf(t, path); got != mode {
		t.Errorf("mode of %s = %v, want %v", path, got, mode)
	}
}

// modeOf is the permission bits of the path.
func modeOf(t *testing.T, path string) fs.FileMode {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	return info.Mode().Perm()
}
