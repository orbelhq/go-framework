package orbel_test

import (
	"bytes"
	"errors"
	"io/fs"
	"mime/multipart"
	"os"
	"path/filepath"
	"testing"

	orbel "github.com/orbelhq/go-framework"
)

// stored returns the file of a form read the way a server reads a large upload: kept in a temporary file, which
// removeTemporary deletes.
func stored(t *testing.T, content []byte) (file *multipart.FileHeader, removeTemporary func()) {
	t.Helper()

	form, err := multipartReader(t, content).ReadForm(0)
	if err != nil {
		t.Fatal(err)
	}

	removeTemporary = func() { _ = form.RemoveAll() }
	t.Cleanup(removeTemporary)

	return form.File["file"][0], removeTemporary
}

// multipartReader reads a form with the file notes.txt.
func multipartReader(t *testing.T, content []byte) *multipart.Reader {
	t.Helper()

	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)

	if err := errors.Join(writeNotes(writer, content), writer.Close()); err != nil {
		t.Fatal(err)
	}

	return multipart.NewReader(body, writer.Boundary())
}

// writeNotes writes the file notes.txt in the form.
func writeNotes(writer *multipart.Writer, content []byte) error {
	part, err := writer.CreateFormFile("file", "notes.txt")
	if err != nil {
		return err
	}

	_, err = part.Write(content)

	return err
}

func TestAnUploadReportsWhatTheDiskRefuses(t *testing.T) {
	file, removeTemporary := stored(t, []byte("notes"))
	_, underAFile := built(t, configured(orbel.New, uploadsIn(emptyFile(t)))).Upload(file, "notes")
	removeTemporary()
	_, withoutTemporary := built(t, orbel.New).Upload(file, "notes")

	if underAFile == nil || !errors.Is(withoutTemporary, fs.ErrNotExist) {
		t.Errorf("Upload() = %v under a file, %v without its temporary file", underAFile, withoutTemporary)
	}
}

// emptyFile is the path of an empty file.
func emptyFile(t *testing.T) string {
	t.Helper()

	file := filepath.Join(t.TempDir(), "uploads")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	return file
}
