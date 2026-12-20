package orbel

import (
	"crypto/rand"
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
	extension  = regexp.MustCompile(`^[a-z0-9]{1,8}$`)
	// runnable lists the extensions a web server could run or a browser could execute: an upload never keeps them.
	runnable = regexp.MustCompile(`^(php\d?|phtml|phar|pht|phps|cgi|pl|py|rb|sh|exe|html?|xhtml|svg|js|mjs)$`)
)

// Upload stores an uploaded file under storage/uploads/{folder} (UPLOAD_PATH) with a random name, and returns its
// path from the storage folder: uploads/avatars/9f2c1ab3e4d5f607.png. The client file name is never used.
func (a *App) Upload(file *multipart.FileHeader, folder string) (string, error) {
	if !folderName.MatchString(folder) {
		return "", fmt.Errorf("orbel: %q is not a valid folder name", folder)
	}

	random := make([]byte, 8)
	_, _ = rand.Read(random)
	name := hex.EncodeToString(random) + safeExtension(file.Filename)
	dir := filepath.Join(a.Env.Get("UPLOAD_PATH", "storage/uploads"), folder)

	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}

	return path.Join("uploads", folder, name), copyTo(file, filepath.Join(dir, name))
}

func safeExtension(filename string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))

	if !extension.MatchString(ext) || runnable.MatchString(ext) {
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
