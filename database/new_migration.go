package database

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/orbelhq/go-framework/v2/internal/noun"
)

// The modes of a migration and of the folders made for it, sources of the project: the umask of the developer
// decides, as for a file of an editor. The commands of the console use the same modes (console/console.go).
const (
	sourceFile   fs.FileMode = 0o666
	sourceFolder fs.FileMode = 0o777
)

// NewMigration writes the next migration of dir, 0002_create_posts.sql for "create_posts", and returns its path. It
// makes dir and its missing parents. Of calls at once that choose the same file, one writes it, and the others fail
// with an error that is fs.ErrExist.
func NewMigration(dir, name string) (string, error) {
	return WriteMigration(dir, name, migrationGuide)
}

// WriteMigration is NewMigration with the SQL of the migration.
func WriteMigration(dir, name, sql string) (string, error) {
	if !noun.IsSnake(name) {
		return "", fmt.Errorf("orbel: name the migration in snake_case, such as create_posts, not %q", name)
	}

	dir = filepath.Clean(dir)

	folder, err := createFolder(dir)
	if err != nil {
		return "", err
	}

	file, err := writeNext(folder, name, sql)

	return filepath.Join(dir, file), errors.Join(err, folder.Close())
}

// createFolder opens dir, which it makes with its missing parents. An os.Root refuses a path that leaves it, by ".."
// or by an absolute link, so no fixed ancestor can hold dir: the root is the nearest folder that exists, where the path
// is resolved as by any program. The top of a path has no parent: only a missing volume, on Windows, stops there.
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
func writeNext(folder *os.Root, name, sql string) (string, error) {
	file := fmt.Sprintf("%04d_%s.sql", nextAfter(sqlFiles(folder)), name)

	created, err := folder.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, sourceFile)
	if err != nil {
		return file, err
	}

	_, err = created.WriteString("-- " + name + migrationHeader + sql)

	return file, errors.Join(err, created.Close())
}

// migrationHeader follows the name of a migration on its first line.
const migrationHeader = ": applied once by orbel migrate, in a transaction.\n"

// migrationGuide is a migration to write: what a file of each database writes in its own way.
const migrationGuide = `-- On MySQL, each CREATE, ALTER or DROP commits at once: keep one of them per file.
-- The id column of a table of store.NewTable, on each database:
--   SQLite:     id INTEGER PRIMARY KEY AUTOINCREMENT
--   PostgreSQL: id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY
--   MySQL:      id BIGINT AUTO_INCREMENT PRIMARY KEY
-- MySQL ignores a REFERENCES written on a column: write FOREIGN KEY (user_id) REFERENCES users (id) after the columns.
`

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
