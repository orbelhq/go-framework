package database

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/orbelhq/go-framework/internal/noun"
)

// The modes of a migration and of the folders made for it, sources of the project: the umask of the developer
// decides, as for a file of an editor. The commands of the console use the same modes (console/console.go).
const (
	sourceFile   fs.FileMode = 0o666
	sourceFolder fs.FileMode = 0o777
)

// NewMigration writes the next migration of dir, 0002_create_posts.sql for "create_posts", and returns its path. It
// makes dir and its missing parents.
func NewMigration(dir, name string) (string, error) {
	if !noun.IsSnake(name) {
		return "", fmt.Errorf("orbel: name the migration in snake_case, such as create_posts, not %q", name)
	}

	dir = filepath.Clean(dir)

	folder, err := createFolder(dir)
	if err != nil {
		return "", err
	}

	file, err := writeNext(folder, name)

	return filepath.Join(dir, file), errors.Join(err, folder.Close())
}

// createFolder opens dir, which it makes with its missing parents. The top of a path has no parent to make it in:
// only a missing volume, on Windows, stops there.
func createFolder(dir string) (*os.Root, error) {
	folder, err := os.OpenRoot(dir)
	if !errors.Is(err, fs.ErrNotExist) || filepath.Dir(dir) == dir {
		return folder, err
	}

	return createIn(filepath.Dir(dir), filepath.Base(dir))
}

// createIn makes the folder name in parentDir, which it makes if needed, and opens it.
func createIn(parentDir, name string) (*os.Root, error) {
	parent, err := createFolder(parentDir)
	if err != nil {
		return nil, err
	}

	defer func() { _ = parent.Close() }()

	if err := parent.MkdirAll(name, sourceFolder); err != nil {
		return nil, err
	}

	return parent.OpenRoot(name)
}

// writeNext writes the next migration in the folder and returns its name.
func writeNext(folder *os.Root, name string) (string, error) {
	file := fmt.Sprintf("%04d_%s.sql", nextAfter(sqlFiles(folder)), name)
	content := "-- " + name + ": applied once by orbel migrate, in a transaction.\n" +
		"-- On MySQL, each CREATE, ALTER or DROP commits at once: keep one of them per file.\n"

	return file, folder.WriteFile(file, []byte(content), sourceFile)
}

// nextAfter is the number after the largest prefix of the names, 1 for none.
func nextAfter(names []string) int {
	next := 1

	for _, existing := range names {
		prefix, _, _ := strings.Cut(existing, "_")
		number, _ := strconv.Atoi(prefix)
		next = max(next, number+1)
	}

	return next
}
