package orbel

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/orbelhq/go-framework/internal/noun"
	"github.com/orbelhq/go-framework/internal/validation"
	"github.com/orbelhq/go-framework/problem"
)

// maxForm is the largest multipart/form-data body read, 10 MB, of which maxFormMemory is kept in memory and the rest in
// temporary files.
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

// Upload stores an uploaded file under storage/uploads/{folder} (UPLOAD_PATH) with a random name, and returns its
// path from the storage folder: uploads/avatars/9f2c1ab3e4d5f607.png. The client file name is never used: the
// extension comes from the content when it tells the type, such as a GIF named photo.png that is kept as .gif, and
// otherwise from the extension of the client file name when it is a safe one. A copy that fails leaves no file.
func (a *App) Upload(file *multipart.FileHeader, folder string) (string, error) {
	dir, err := a.uploadFolder(folder)

	if err != nil {
		return "", err
	}

	name := strings.ToLower(rand.Text()) + extension(file)

	if err := copyTo(file, dir, name); err != nil {
		return "", err
	}

	return path.Join("uploads", folder, name), nil
}

// uploadFolder is the folder of the uploads named folder, created when missing.
func (a *App) uploadFolder(folder string) (string, error) {
	if !noun.IsSnake(folder) {
		return "", fmt.Errorf("orbel: %q is not a valid folder name", folder)
	}

	dir := filepath.Join(a.config.UploadPath, folder)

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

// readForm reads the fields of a multipart/form-data body, typed by their rules, and its files: the first file
// of each field.
func readForm(w http.ResponseWriter, r *http.Request, rules validation.Rules) (map[string]any, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxForm)

	if err := r.ParseMultipartForm(maxFormMemory); err != nil {
		return nil, formError(err)
	}

	input := validation.Cast(r.MultipartForm.Value, rules)
	maps.Copy(input, firstFiles(r.MultipartForm.File))

	return input, nil
}

// formError is the 413 of a form beyond 10 MB, the 400 of a form that cannot be read.
func formError(err error) error {
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		return problem.New(http.StatusRequestEntityTooLarge, "The request body is larger than 10 MB.")
	}

	return problem.New(http.StatusBadRequest, "The request body is not a valid multipart form.")
}

// firstFiles is the first file of each field. A parsed form only lists a field that holds a file.
func firstFiles(files map[string][]*multipart.FileHeader) map[string]any {
	first := make(map[string]any, len(files))

	for field, headers := range files {
		first[field] = headers[0]
	}

	return first
}

// removeFiles deletes the temporary files of a multipart form once the handler has returned.
func removeFiles(r *http.Request) {
	if r.MultipartForm != nil {
		_ = r.MultipartForm.RemoveAll()
	}
}
