// Package file writes the files of the cache and of the JSON tables.
package file

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Write writes the content in a temporary file next to path, then renames it to path, so that a reader never sees
// half a file, even after a crash. The folder is created when it is missing.
func Write(path string, content []byte) error {
	dir := filepath.Dir(path)

	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}

	temporary, err := os.CreateTemp(dir, "*.tmp")

	if err != nil {
		return err
	}

	_, err = temporary.Write(content)
	err = errors.Join(err, temporary.Close())

	if err == nil {
		err = os.Rename(temporary.Name(), path)
	}

	return errors.Join(err, removeIfLeft(temporary.Name()))
}

func removeIfLeft(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}
