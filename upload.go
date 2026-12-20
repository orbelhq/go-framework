package orbel

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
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
)

// Upload stores an uploaded file under storage/uploads/{folder} (UPLOAD_PATH) with a random name, and returns its
// path from the storage folder: uploads/avatars/9f2c1ab3e4d5f607.png. The client file name is never used.
func (a *App) Upload(file *multipart.FileHeader, folder string) (string, error) {
	if !folderName.MatchString(folder) {
		return "", fmt.Errorf("orbel: %q is not a valid folder name", folder)
	}

	name := hex.EncodeToString(randomBytes(8)) + safeExtension(file.Filename)
	dir := filepath.Join(a.Env.Get("UPLOAD_PATH", "storage/uploads"), folder)

	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}

	return path.Join("uploads", folder, name), copyTo(file, filepath.Join(dir, name))
}

func safeExtension(filename string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))

	if !kept.MatchString(ext) {
		return ""
	}

	return "." + ext
}

func copyTo(file *multipart.FileHeader, target string) error {
	source, err := file.Open()

	if err != nil {
		return err
	}

	destination, err := os.OpenFile(filepath.Clean(target), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)

	if err != nil {
		return errors.Join(err, source.Close())
	}

	_, err = io.Copy(destination, source)

	return errors.Join(err, destination.Close(), source.Close())
}
