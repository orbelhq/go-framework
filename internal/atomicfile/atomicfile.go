// Package atomicfile writes a file whole or not at all: the files of the cache and of the JSON tables.
package atomicfile

import (
	"crypto/rand"
	"errors"
	"os"
)

// Write writes the content in a temporary file of dir, flushes it to the disk, then renames it to name and flushes
// the folder, so that a reader never sees half a file, even after a crash or a power cut. It creates dir if needed.
func Write(dir, name string, content []byte) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}

	folder, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}

	defer func() { _ = folder.Close() }()

	return write(folder, name, content)
}

// write writes the file in a folder already open.
func write(folder *os.Root, name string, content []byte) error {
	entries, err := folder.Open(".")
	if err != nil {
		return err
	}

	defer func() { _ = entries.Close() }()

	if err := replace(folder, name, content); err != nil {
		return err
	}

	return entries.Sync()
}

// replace writes the content in a new temporary file, then renames it to name; a file it cannot rename is removed.
func replace(folder *os.Root, name string, content []byte) error {
	temporary := rand.Text() + ".tmp"

	if err := create(folder, temporary, content); err != nil {
		return err
	}

	if err := folder.Rename(temporary, name); err != nil {
		return errors.Join(err, folder.Remove(temporary))
	}

	return nil
}

// create creates the file with the content, flushed to the disk; a file it cannot fill is removed.
func create(folder *os.Root, name string, content []byte) error {
	file, err := folder.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}

	if err := fill(file, content); err != nil {
		return errors.Join(err, folder.Remove(name))
	}

	return nil
}

// fill writes the content in the file, flushes it to the disk and closes it, whatever fails.
func fill(file *os.File, content []byte) (err error) {
	defer func() { err = errors.Join(err, file.Close()) }()

	if _, err := file.Write(content); err != nil {
		return err
	}

	return file.Sync()
}
