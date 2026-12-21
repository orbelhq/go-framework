package orbel

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	folderName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	// kept lists the extensions an upload keeps: images, documents, sound, video and archives, never one that a web
	// server could run or a browser could render as a page, such as php, html, svg or xml.
	kept = regexp.MustCompile(`^(jpe?g|png|gif|webp|avif|heic|bmp|tiff?|ico|pdf|txt|csv|md|json|rtf|docx?|xlsx?|pptx?|` +
		`od[tsp]|mp3|wav|ogg|oga|flac|m4a|aac|mp4|m4v|mov|webm|ogv|avi|mkv|zip|gz|tgz|bz2|xz|7z|rar|tar|epub)$`)
	// sniffed gives the extension of the types that http.DetectContentType knows for sure from the first bytes. An
	// office document is a zip to it: its extension comes from the client file name.
	sniffed = map[string]string{
		"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp", "image/bmp": ".bmp",
		"application/pdf": ".pdf", "audio/mpeg": ".mp3", "audio/wave": ".wav", "video/mp4": ".mp4",
		"video/webm": ".webm", "video/avi": ".avi",
	}
)

// Upload stores an uploaded file under storage/uploads/{folder} (UPLOAD_PATH) with a random name, and returns its
// path from the storage folder: uploads/avatars/9f2c1ab3e4d5f607.png. The client file name is never used: the
// extension comes from the content when it tells the type, such as a GIF named photo.png that is kept as .gif, and
// otherwise from the extension of the client file name when it is a safe one.
func (a *App) Upload(file *multipart.FileHeader, folder string) (string, error) {
	if !folderName.MatchString(folder) {
		return "", fmt.Errorf("orbel: %q is not a valid folder name", folder)
	}

	name := hex.EncodeToString(randomBytes(8)) + extension(file)
	dir := filepath.Join(a.Env.Get("UPLOAD_PATH", "storage/uploads"), folder)

	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}

	if err := copyTo(file, dir, name); err != nil {
		return "", err
	}

	return path.Join("uploads", folder, name), nil
}

func extension(file *multipart.FileHeader) string {
	if content, err := file.Open(); err == nil {
		head := make([]byte, 512)
		n, _ := io.ReadFull(content, head)
		_ = content.Close()

		if ext, ok := sniffed[http.DetectContentType(head[:n])]; ok {
			return ext
		}
	}

	return safeExtension(file.Filename)
}

func safeExtension(filename string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))

	if !kept.MatchString(ext) {
		return ""
	}

	return "." + ext
}

// copyTo copies the uploaded file to a new file of the folder.
func copyTo(file *multipart.FileHeader, dir, name string) (err error) {
	folder, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}

	defer func() { _ = folder.Close() }()

	source, err := file.Open()
	if err != nil {
		return err
	}

	defer func() { _ = source.Close() }()

	destination, err := folder.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}

	defer func() { err = errors.Join(err, destination.Close()) }()

	_, err = io.Copy(destination, source)

	return err
}
