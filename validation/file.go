package validation

import (
	"errors"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"slices"
)

var images = []string{"image/jpeg", "image/png", "image/gif", "image/webp"}

// isImage tells whether the upload is a JPEG, PNG, GIF or WebP image, by its content, never by the type the
// client sent.
func isImage(value any) bool {
	file, ok := value.(*multipart.FileHeader)

	if !ok {
		return false
	}

	content, err := file.Open()

	if err != nil {
		return false
	}

	head := make([]byte, 512)
	n, err := io.ReadFull(content, head)
	closed := content.Close()

	if (err != nil && !errors.Is(err, io.ErrUnexpectedEOF)) || closed != nil {
		return false
	}

	return slices.Contains(images, http.DetectContentType(head[:n]))
}

// kilobytes is the size of an upload that min and max compare.
func kilobytes(file *multipart.FileHeader) float64 {
	return math.Ceil(float64(file.Size) / 1024)
}
