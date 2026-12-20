// Package file writes the files of the cache and of the JSON tables.
package file

import (
	"errors"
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

	if err != nil {
		return errors.Join(err, os.Remove(temporary.Name()))
	}

	return nil
}
