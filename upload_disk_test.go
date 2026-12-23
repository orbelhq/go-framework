package orbel_test

import (
	"bytes"
	"errors"
	"io/fs"
	"mime/multipart"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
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
	_, underAFile := built(t, empty, uploadsIn(emptyFile(t))).Uploads().Store(file, "notes")
	removeTemporary()
	_, withoutTemporary := built(t, empty).Uploads().Store(file, "notes")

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

func TestAStoredFileIsLocatedByItsPathAndDeletedOnce(t *testing.T) {
	file, removeTemporary := stored(t, []byte("notes"))
	defer removeTemporary()

	uploads := built(t, empty).Uploads()
	path, storeErr := uploads.Store(file, "notes")
	located, isStored := uploads.Locate(path)
	content, readErr := fs.ReadFile(os.DirFS(filepath.Dir(located)), filepath.Base(located))
	first, firstErr := uploads.Delete(path)
	second, secondErr := uploads.Delete(path)
	got := []any{errors.Join(storeErr, readErr, firstErr, secondErr), isStored, string(content), first, second}

	if !reflect.DeepEqual(got, []any{nil, true, "notes", true, false}) {
		t.Errorf("error, located, content, first and second Delete = %v", got)
	}
}

func TestAnyOtherPathIsThatOfNoFile(t *testing.T) {
	uploads, name := built(t, empty).Uploads(), strings.Repeat("a", 26)

	for _, path := range []string{
		"", "notes/" + name + ".txt", "uploads/" + name + ".txt", "uploads/../" + name + ".txt", "uploads/notes/..",
		"uploads/notes/.env", "/uploads/notes/" + name + ".txt", "uploads/notes/" + name + ".txt\n",
		"uploads/notes/" + name + ".tar.gz", "uploads/notes/" + name + "/a.txt", "uploads/notes/../" + name + ".txt",
	} {
		_, isStored := uploads.Locate(path)
		isDeleted, err := uploads.Delete(path)

		if isStored || isDeleted || err != nil {
			t.Errorf("%q = %v, deleted %v, %v, want no file", path, isStored, isDeleted, err)
		}
	}
}

func TestAFileThatCannotBeDeletedIsAnError(t *testing.T) {
	folder := t.TempDir()
	path := "notes/" + strings.Repeat("a", 26)

	// A folder that is not empty, in the place of the file.
	if err := os.MkdirAll(filepath.Join(folder, path, "kept"), 0o750); err != nil {
		t.Fatal(err)
	}

	if isDeleted, err := built(t, empty, uploadsIn(folder)).Uploads().Delete("uploads/" + path); isDeleted || err == nil {
		t.Errorf("Delete = %v, %v, want an error", isDeleted, err)
	}
}
