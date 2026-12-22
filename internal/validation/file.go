package validation

import (
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"slices"
)

var imageTypes = []string{"image/jpeg", "image/png", "image/gif", "image/webp"}

// isImage tells whether the upload is a JPEG, PNG, GIF or WebP image, by its content, never by the type the
// client sent. The error is that of an upload that cannot be read, such as its temporary file on a failing disk.
func isImage(value any) (bool, error) {
	file, ok := value.(*multipart.FileHeader)
	if !ok {
		return false, nil
	}

	head, err := readHead(file)

	return slices.Contains(imageTypes, http.DetectContentType(head)), err
}

// readHead reads the first 512 bytes of an upload, which tell its type. The file was just opened: a read that
// fails gives fewer bytes, which are no image. Closing a read-only file loses nothing.
func readHead(file *multipart.FileHeader) ([]byte, error) {
	content, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("validation: the upload %s cannot be opened: %w", file.Filename, err)
	}

	head := make([]byte, 512)
	n, _ := io.ReadFull(content, head)
	_ = content.Close()

	return head[:n], nil
}

// kilobytes is the size of an upload that min and max compare.
func kilobytes(file *multipart.FileHeader) float64 {
	return math.Ceil(float64(file.Size) / 1024)
}
