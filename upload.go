package orbel

import (
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/orbelhq/go-framework/v3/internal/noun"
	"github.com/orbelhq/go-framework/v3/problem"
)

// maxForm is the largest multipart/form-data body read, 10 MB, unless the route sets another limit. Of a form,
// maxFormMemory is kept in memory and the rest in temporary files.
const (
	maxForm       = 10 << 20
	maxFormMemory = 1 << 20
)

var (
	// safeExtensions lists the extensions an upload keeps: images, documents, sound, video and archives, never one
	// that a web server could run or a browser could render as a page, such as php, html, svg or xml.
	safeExtensions = regexp.MustCompile(`^(jpe?g|png|gif|webp|avif|heic|bmp|tiff?|ico|pdf|txt|csv|md|json|rtf|` +
		`docx?|xlsx?|pptx?|od[tsp]|mp3|wav|ogg|oga|flac|m4a|aac|mp4|m4v|mov|webm|ogv|avi|mkv|zip|gz|tgz|bz2|xz|7z|` +
		`rar|tar|epub)$`)
	// extensionsByType gives the extension of the types that http.DetectContentType knows for sure from the first
	// bytes. An office document is a zip to it: its extension comes from the client file name.
	extensionsByType = map[string]string{
		"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp", "image/bmp": ".bmp",
		"application/pdf": ".pdf", "audio/mpeg": ".mp3", "audio/wave": ".wav", "video/mp4": ".mp4",
		"video/webm": ".webm", "video/avi": ".avi",
	}
)

// Uploads are the files that the clients of the API sent, under storage/uploads (UPLOAD_PATH): app.Uploads().
type Uploads struct{ folder string }

// storedPath is the path of a stored file, as Store gives it.
var storedPath = regexp.MustCompile(`^uploads/([a-z][a-z0-9_]*/[a-z2-7]{26}(?:\.[a-z0-9]+)?)$`)

// Locate gives where the file of a path that Store gave is on the disk, to send it: false for any other path, so that
// no text of a client reaches another file. The file may be missing.
//
// Check first that the client may read it, and send Content-Disposition: attachment with a file that is no image.
func (u *Uploads) Locate(stored string) (string, bool) {
	match := storedPath.FindStringSubmatch(stored)
	if match == nil {
		return "", false
	}

	return filepath.Join(u.folder, match[1]), true
}

// Delete deletes the file of a path that Store gave, and tells whether there was one.
func (u *Uploads) Delete(stored string) (bool, error) {
	file, isStored := u.Locate(stored)
	if !isStored {
		return false, nil
	}

	err := os.Remove(file)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	return err == nil, err
}

// Store keeps an uploaded file in a folder of the uploads with a random name, and returns its
// path from the storage folder: uploads/avatars/9f2c1ab3e4d5f607.png. The client file name is never used: the
// extension comes from the content when it tells the type, such as a GIF named photo.png that is kept as .gif, and
// otherwise from the extension of the client file name when it is a safe one. A copy that fails leaves no file.
func (u *Uploads) Store(file *multipart.FileHeader, folder string) (string, error) {
	dir, err := u.create(folder)

	if err != nil {
		return "", err
	}

	name := strings.ToLower(rand.Text()) + extension(file)

	if err := copyTo(file, dir, name); err != nil {
		return "", err
	}

	return path.Join("uploads", folder, name), nil
}

// create creates a folder of the uploads when it is missing, and gives where it is.
func (u *Uploads) create(folder string) (string, error) {
	if !noun.IsSnake(folder) {
		return "", fmt.Errorf("orbel: %q is not a valid folder name", folder)
	}

	dir := filepath.Join(u.folder, folder)

	return dir, os.MkdirAll(dir, 0o750)
}

func extension(file *multipart.FileHeader) string {
	if ext, ok := extensionsByType[sniff(file)]; ok {
		return ext
	}

	return safeExtension(file.Filename)
}

// sniff is the content type that the first 512 bytes of the file tell, empty when the file cannot be read.
func sniff(file *multipart.FileHeader) string {
	content, err := file.Open()

	if err != nil {
		return ""
	}

	defer func() { _ = content.Close() }()

	head := make([]byte, 512)
	n, _ := io.ReadFull(content, head)

	return http.DetectContentType(head[:n])
}

func safeExtension(filename string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))

	if !safeExtensions.MatchString(ext) {
		return ""
	}

	return "." + ext
}

// copyTo copies the uploaded file to a new file of the folder.
func copyTo(file *multipart.FileHeader, dir, name string) error {
	source, err := file.Open()

	if err != nil {
		return err
	}

	defer func() { _ = source.Close() }()

	return writeIn(dir, name, source)
}

// writeIn writes the source to a new file of the folder, which no path can leave.
func writeIn(dir, name string, source io.Reader) error {
	folder, err := os.OpenRoot(dir)

	if err != nil {
		return err
	}

	defer func() { _ = folder.Close() }()

	return create(folder, name, source)
}

// create writes the source to a new file, and removes the file when the copy fails.
func create(folder *os.Root, name string, source io.Reader) error {
	destination, err := folder.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)

	if err != nil {
		return err
	}

	_, err = io.Copy(destination, source)

	return removeOnError(folder, name, errors.Join(err, destination.Close()))
}

func removeOnError(folder *os.Root, name string, err error) error {
	if err == nil {
		return nil
	}

	return errors.Join(err, folder.Remove(name))
}

// readForm reads the fields of a multipart/form-data body, typed by their rules, and its files: the last file
// of each field.
func (route *mountedRoute) readForm(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	r.Body = http.MaxBytesReader(w, r.Body, cmp.Or(route.maxBody, maxForm))

	if err := r.ParseMultipartForm(maxFormMemory); err != nil {
		return nil, formError(err)
	}

	input := route.input.body.rules.Cast(r.MultipartForm.Value)
	maps.Copy(input, lastFiles(r.MultipartForm.File))

	return input, nil
}

// formError is the 413 of a form beyond its limit, the 400 of a form that cannot be read.
func formError(err error) error {
	if beyond, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		return tooLargeBody(beyond)
	}

	return problem.New(http.StatusBadRequest, "The request body is not a valid multipart form.")
}

// lastFiles is the last file of each field. A parsed form only lists a field that holds a file.
func lastFiles(files map[string][]*multipart.FileHeader) map[string]any {
	last := make(map[string]any, len(files))

	for field, headers := range files {
		last[field] = headers[len(headers)-1]
	}

	return last
}

// removeFiles deletes the temporary files of a multipart form once the handler has returned.
func removeFiles(r *http.Request) {
	if r.MultipartForm != nil {
		_ = r.MultipartForm.RemoveAll()
	}
}
